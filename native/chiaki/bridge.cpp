// Hum Studio -> unmodified CHiAKi acoustic model and vocoder. The
// workstation owns lyric/phrase timing, model inputs and final audio placement.
// Stdout: frame results, all diagnostics go to stderr. No GPU or network.
#define ORT_API_MANUAL_INIT
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <fcntl.h>
#include <io.h>
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdio>
#include <filesystem>
#include <fstream>
#include <limits>
#include <stdexcept>
#include <vector>
#include "onnxruntime_cxx_api.h"

using namespace std;
namespace fs = std::filesystem;
constexpr size_t hop = 512, mel_size = 128, hidden_size = 384;
constexpr uint32_t max_frames = 3500, max_phones = 2300;

template<class T>
void read_items(T* p, size_t n) {
    if (fread(p, sizeof(T), n, stdin) != n) throw runtime_error("Unexpected end of score packet");
}
template<class T>
void output(const T* p, size_t n) {
    if (fwrite(p, sizeof(T), n, stdout) != n) throw runtime_error("Audio output pipe closed");
}
template<class T>
vector<T> read_items(size_t n) {
    vector<T> v(n);
    read_items(v.data(), n);
    return v;
}
fs::path model_directory() {
    vector<wchar_t> buf(32768);
    auto n = GetModuleFileNameW(nullptr, buf.data(), static_cast<DWORD>(buf.size()));
    if (n == 0 || n >= buf.size()) throw runtime_error("Unable to locate the singer executable");
    return fs::path(wstring(buf.data(),n)).parent_path();
}
void initialize(const fs::path& dir) {
    auto dll = dir / L"onnxruntime.dll";
    auto module = LoadLibraryExW(dll.c_str(),nullptr,LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|LOAD_LIBRARY_SEARCH_DEFAULT_DIRS);
    if (!module) throw runtime_error("Cannot load the CHiAKi ONNX runtime (check the portable package and Microsoft VC++ x64 Redistributable)");
    auto getbase = reinterpret_cast<const OrtApiBase*(ORT_API_CALL*)()>(GetProcAddress(module,"OrtGetApiBase"));
    if (!getbase || !getbase()->GetApi(ORT_API_VERSION)) throw runtime_error("Incompatible CHiAKi ONNX runtime");
    Ort::InitApi(getbase()->GetApi(ORT_API_VERSION));
}

struct singer {
    Ort::Env env{ORT_LOGGING_LEVEL_ERROR,"HumStudio"};
    Ort::SessionOptions opt;
    Ort::MemoryInfo cpu = Ort::MemoryInfo::CreateCpu(OrtArenaAllocator, OrtMemTypeDefault);
    Ort::Session acoustic{nullptr}, vocoder{nullptr};
    array<float, hidden_size> speaker{};
    singer(const fs::path& dir) {
        SYSTEM_INFO info;
        GetSystemInfo(&info);
        opt.SetIntraOpNumThreads(static_cast<int>(clamp<DWORD>(info.dwNumberOfProcessors/3, 2, 6)));
        opt.SetInterOpNumThreads(1);
        opt.SetGraphOptimizationLevel(GraphOptimizationLevel::ORT_ENABLE_EXTENDED);
        opt.AddConfigEntry("session.intra_op.allow_spinning","0");
        acoustic = Ort::Session(env,(dir / L"acoustic.onnx").c_str(),opt);
        vocoder = Ort::Session(env,(dir / L"chiaki_vocoder_2026.12.1.onnx").c_str(),opt);
        ifstream e(dir / L"chiaki.emb",ios::binary);
        if(!e.read(reinterpret_cast<char*>(speaker.data()),sizeof(speaker))) throw runtime_error("Missing CHiAKi speaker embedding");
    }

    vector<Ort::Value> infer(uint32_t notes, uint32_t frames, uint32_t steps) {
        auto phones = read_items<int64_t>(notes);
        auto dur = read_items<int64_t>(notes);
        auto languages = read_items<int64_t>(notes);
        auto f0 = read_items<float>(frames);
        auto air = read_items<float>(frames);
        auto tension = read_items<float>(frames);
        uint64_t sum = 0;
        for(size_t i=0;i<notes;i++) {
            if(phones[i]<1 || phones[i]>2500 || dur[i]<1 || dur[i]>frames ||
               languages[i]<0 || languages[i]>29) throw runtime_error("Invalid phone in score packet");
            sum += dur[i];
        }
        if(sum!=frames) throw runtime_error("Phone timing does not fill phrase");
        for(size_t i=0;i<frames;i++) {
            if(!isfinite(f0[i]) || f0[i]<0 || f0[i]>3000 ||
               !isfinite(air[i]) || air[i]<-80 || air[i]>8 ||
               !isfinite(tension[i]) || abs(tension[i])>9) throw runtime_error("Invalid acoustic controls");
        }

        array<int64_t,2> ps{1,notes}, ts{1,frames};
        array<int64_t,3> ls{1,frames,hidden_size};
        int64_t steps64=steps;
        float depth=.3f;
        vector<float> embedding(frames*hidden_size), gender(frames,0), speed(frames,1);
        for(size_t i=0;i<frames;i++)copy(speaker.begin(),speaker.end(),embedding.data()+i*hidden_size);
        const char* names[]{"tokens","durations","languages","f0","breathiness","tension","gender","velocity","spk_embed","steps","depth"};
        const char* mel_name[]{"mel"};
        vector<Ort::Value> in;
        in.reserve(size(names));
        auto view = [&](auto& v,const auto& shape) {
            using T = typename decay_t<decltype(v)>::value_type;
            in.push_back(Ort::Value::CreateTensor<T>(cpu,v.data(),v.size(),shape.data(),shape.size()));
        };
        view(phones,ps); view(dur,ps); view(languages,ps); view(f0,ts); view(air,ts); view(tension,ts);
        view(gender,ts); view(speed,ts); view(embedding,ls);
        in.push_back(Ort::Value::CreateTensor<int64_t>(cpu,&steps64,1,nullptr,0));
        in.push_back(Ort::Value::CreateTensor<float>(cpu,&depth,1,nullptr,0));
        auto mel = acoustic.Run(Ort::RunOptions{nullptr},names,in.data(),in.size(),mel_name,1);
        auto mel_dims = mel[0].GetTensorTypeAndShapeInfo().GetShape();
        if(mel_dims!=vector<int64_t>{1,frames,mel_size})throw runtime_error("Unexpected mel shape");
        mel.push_back(Ort::Value::CreateTensor<float>(cpu,f0.data(),f0.size(),ts.data(),2));
        const char* vnames[]{"mel","f0"};
        const char* vout[]{"waveform"};
        return vocoder.Run(Ort::RunOptions{nullptr},vnames,mel.data(),2,vout,1);
    }
};

int main() {
    if(_setmode(_fileno(stdin),_O_BINARY)==-1 || _setmode(_fileno(stdout),_O_BINARY)==-1)return 2;
    try {
        auto dir=model_directory();
        initialize(dir);
        singer render(dir);
        for(;;) {
            uint32_t n;
            if(fread(&n,4,1,stdin)!=1) {
                if(feof(stdin))break;
                throw runtime_error("Unable to read score packet");
            }
            if(n==0)break;
            uint32_t f,steps;
            read_items(&f,1); read_items(&steps,1);
            if(n>max_phones||f<4||f>max_frames||steps<4||steps>60) throw runtime_error("Phrase exceeds model bounds");
            auto pcm=render.infer(n,f,steps);
            auto dims=pcm[0].GetTensorTypeAndShapeInfo().GetShape();
            if(dims!=vector<int64_t>{1,static_cast<int64_t>(f*hop)}) throw runtime_error("Unexpected vocal sample length");
            uint32_t samples=f*hop;
            output(&samples,1);
            output(pcm[0].GetTensorData<float>(),samples);
            if(fflush(stdout)!=0)throw runtime_error("Could not flush audio output");
        }
        return 0;
    } catch(const std::exception& ex) {
        fprintf(stderr,"%s\n",ex.what());
        return 3;
    }
}

