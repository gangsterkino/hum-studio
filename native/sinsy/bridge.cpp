// Thin offline adapter for Sinsy. No microphone, file arguments, network,
// or workstation state. Input: one phrase, 480 PPQ, one UTF-8 kana per note.
// Output: mono f32le at 48 kHz. All rendering decisions happen in Go.
#include <algorithm>
#include <cstdio>
#include <iostream>
#include <cmath>
#include <memory>
#include <string>
#include <vector>
#include "sinsy.h"
#include "HTS_engine.h"

#ifdef _WIN32
#include <fcntl.h>
#include <io.h>
#endif

struct Voice {
    HTS_Engine engine;
    Voice() { HTS_Engine_initialize(&engine); }
    ~Voice() { HTS_Engine_clear(&engine); }
};

int main() {
#ifdef _WIN32
    if (_setmode(_fileno(stdout), _O_BINARY) == -1) return 2;
#endif
    double bpm, alpha;
    int beats;
    if (!(std::cin >> bpm >> beats >> alpha) || !std::isfinite(bpm) ||
        !std::isfinite(alpha) || bpm < 30 || bpm > 300 || beats < 2 ||
        beats > 7 || alpha < 0.4 || alpha > 0.65) return 3;

    sinsy::Sinsy synth;
    Voice voice;
    auto &engine = voice.engine;
    char name[] = "nitech_jp_song070_f001.htsvoice";
    char *bank[] = {name};
    if (!synth.setLanguages("j", "dic") || !HTS_Engine_load(&engine, bank, 1) ||
        HTS_Engine_get_sampling_frequency(&engine) != 48000 ||
        HTS_Engine_get_fperiod(&engine) != 240) return 4;
    HTS_Engine_set_phoneme_alignment_flag(&engine, TRUE);
    HTS_Engine_set_alpha(&engine, alpha);
    if (!synth.setEncoding("UTF-8") || !synth.addTempoMark(bpm) ||
        !synth.addBeatMark(beats, 4)) return 5;

    int duration, pitch, velocity;
    std::string kana;
    int ticks = 0;
    int count;
    if (!(std::cin >> count) || count < 1 || count > 4096) return 6;
    for (int i = 0; i < count; ++i) {
        if (!(std::cin >> duration >> pitch >> velocity >> kana)) return 6;
        if (duration < 1 || duration > 288000 || pitch < -1 || pitch > 127 ||
            (pitch != -1 && pitch < 12) || kana.size() > 24) return 6;
        ticks += duration;
        if (ticks > 288000 || ticks * 60.0 / (480 * bpm) > 65.0) return 6;
        // Sinsy's native IScore API measures quarters in 960 units and
        // counts C0 as 0, where standard MIDI counts C-1 as 0.
        if (pitch == -1) {
            if (!synth.addRest(duration * 2)) return 7;
        } else {
            // Extreme model labels (even C4 on some final vowels) can
            // predict entirely unvoiced phone states. Use an in-range
            // timbre for these notes; actual F0 is supplied separately.
            const int labelPitch = std::max(62, std::min(76, pitch));
            if (!synth.addNote(duration * 2, kana, labelPitch - 12, velocity >= 104,
                               false, sinsy::TIETYPE_NONE, sinsy::SLURTYPE_NONE,
                               sinsy::SYLLABICTYPE_SINGLE)) return 7;
        }
    }
    std::vector<double> control;
    double hz;
    while (std::cin >> hz) {
        if (!std::isfinite(hz) || hz < 0 || hz > 10000 || control.size() >= 13200) return 8;
        control.push_back(hz);
    }
    if (!std::cin.eof() || control.empty()) return 8;
    std::unique_ptr<sinsy::LabelStrings> labels(synth.createLabelData(false, 1, 2));
    if (!labels || !labels->size() || !HTS_Engine_generate_state_sequence_from_strings(
            &engine, const_cast<char **>(labels->getData()), labels->size())) return 9;
    // A sustained vowel may have near-zero variance. Do not apply speech
    // global-variance expansion to such phrases: it can destabilize MLSA.
    for (size_t i = 0; i < engine.sss.nstream; ++i) {
        auto *gv = engine.sss.sstream[i].gv_switch;
        if (gv) std::fill_n(gv, engine.sss.total_state, FALSE);
    }
    if (!HTS_Engine_generate_parameter_sequence(&engine) || engine.pss.nstream != 3) return 9;
    auto &lf0 = engine.pss.pstream[1];
    if (!lf0.msd_flag || lf0.vector_length != 1) return 9;
    // Follow the editor's 5 ms pitch envelope without voicing consonants
    // or rests. Retain a small part of the model's natural fluctuations.
    size_t voiced = 0;
    for (size_t i = 0; i < engine.pss.total_frame; ++i) {
        if (!lf0.msd_flag[i]) continue;
        if (voiced >= lf0.length) return 9;
        double &f = lf0.par[voiced++][0];
        if (i >= control.size() || control[i] == 0) continue;
        const double target = std::log(control[i]);
        f = target + 0.25 * std::max(-0.07, std::min(0.07, f - target));
    }
    if (!HTS_Engine_generate_sample_sequence(&engine)) return 9;
    std::vector<float> pcm(HTS_Engine_get_nsamples(&engine));
    if (pcm.empty()) return 9;
    for (size_t i = 0; i < pcm.size(); ++i) {
        const double x = HTS_Engine_get_generated_speech(&engine, i);
        if (!std::isfinite(x)) return 10;
        pcm[i] = static_cast<float>(x / 32768.);
    }
    return std::fwrite(pcm.data(), sizeof(float), pcm.size(), stdout) == pcm.size() ? 0 : 11;
}
