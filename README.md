# Hum Studio · 0.3.1

Windows x64 的原生音乐工作台，用 **Go + [MyGo](https://github.com/egoist/mygo)** 实现。启动按空格听真人哼唱《山路上的风》。第一轨是从录音提取后校对的旋律，第二轨是原录音，第三轨是千亚纪 CHiAKi 按同一旋律唱出的新词。用右侧「真人原哼 / 歌姬重唱」切换。按 **Ctrl+Shift+J** 在普通话千亚纪和日语 NIT F001 之间换声。**Ctrl+Shift+V** 是在线公开试听与外部歌手目标，选择目标不会替换当前人声。中文操作和授权说明见 [使用说明.txt](使用说明.txt)。

**下载**：[v0.3.1 Windows x64 便携版与日语示例](https://github.com/gangsterkino/hum-studio/releases/tag/v0.3.1)。解压整个 Windows 包，运行 `Hum Studio.exe`。

## 构建便携版

需要 Windows x64、Go 1.27.5 和 PowerShell。MyGo CLI 由 `go.mod` 固定到 v1.0.0-beta.13，不用装 Node、浏览器前端、Python 或全局 MyGo。第一次需要网络下载 Go 模块。

```powershell
$env:CGO_ENABLED = '0'
go mod download
go vet ./...
go test ./...
go tool mygo build -skip-installer -o build
& '.\build\windows-amd64\Hum Studio.exe'
```

请交付整个 `build\windows-amd64` 目录。`mygo.json` 自动复制 `voices`、使用说明和第三方许可，`resources/icon.png` 嵌入 Windows 程序资源。`go run .` 的程序位于临时目录，不能从源码工作目录加载声库。也可直接 `go build -ldflags="-H windowsgui" -o "Hum Studio.exe" .` 在源码根目录试运行。

原生窗口和音乐引擎用 Go。日语与普通话各有独立的 Windows 辅助程序，源码位于 `native`。需要重新分发完整中文合成时，把同版本便携包的 `voices/CHiAKi` 复制到源码的 `voices` 下。源码包不单独分发千亚纪权重；不复制也可构建并播放内置示例，但不能新合成千亚纪人声。重建辅助程序时，解压官方 [Zig 0.14.1](https://ziglang.org/download/) 后，在 MyGo 构建前执行：

```powershell
.\native\sinsy\build.ps1 -Zig 'C:\tools\zig-x86_64-windows-0.14.1\zig.exe'
.\native\chiaki\build.ps1 -Zig 'C:\tools\zig-x86_64-windows-0.14.1\zig.exe'
```

不要删除 `dic/japanese.macron`，原始文件即为空。工作台只在用户确认生成后启动辅助进程。它从固定子目录加载声库和字典，经标准输入输出传递音符、音高和 PCM，不读取任意工程路径。中日文辅助程序产物留在对应的 `.build` 中。中文辅助程序使用 ONNX Runtime 1.24.4 CPU 版；不需要独立显卡。Windows 如果缺少运行库，请安装[微软 VC++ x64 运行库](https://learn.microsoft.com/zh-cn/cpp/windows/latest-supported-vc-redist)。

### 复现真人哼唱示例

根据 [公开原录音页](https://freesound.org/people/PSsoundproject/sounds/183565/) 的署名使用 [FSD50K 183565 原始 WAV](https://huggingface.co/datasets/Fhrozen/FSD50k/blob/main/clips/dev/183565.wav)。安装中文声库组件后运行：

```powershell
go run ./cmd/humdemo '.\183565.wav' '.\build\真人哼唱'
```

生成真实录音的识别初稿、经校对的可编辑工程、录音及歌姬清唱。其中 `山路上的风.hum` 对应 `desk/assets/human-hum.hum`（内嵌开场工程）。诊断用的合成音符夹具只用于测试，不作为此示例的原始输入。

### 另行生成外部编辑器示例

```powershell
go run ./cmd/examples -sing '.\build\windows-amd64\示例'
```

目的目录必须尚不存在。上面的命令离线生成 10 份独唱工程、2 份双子对唱工程、对应的可交换歌谱、伴奏、示范哼唱以及 NIT F001 演唱的 2 份工程与分离干声。若 PATH 能找到支持 libmp3lame 的 FFmpeg，还会导出带声库署名的 MP3；否则生成 WAV。不加 `-sing` 只生成歌谱、伴奏与哼唱。若更改日语开场曲的旋律、歌词或引擎，需用新生成的《夏の手紙》干声 WAV 更新 `desk/assets/letter-nit-f001.wav` 并重新构建。

## 三种声音，不混用

| 路径 | 输入与结果 |
| --- | --- |
| 即时导唱 | Go 合成器按音符发声。用于听旋律、音节和编曲。 |
| 本地演唱 | 千亚纪 CHiAKi v1.8.1 读汉字与拼音。Go 分配声母、韵母与鼻尾时长并生成音高曲线，独立进程用声库原始 DiffSinger ONNX 模型与声码器生成 44.1 kHz 干声。NIT SONG070 F001 仍用 Sinsy / HTS 合成日语假名，或统一唱「ら」「あ」。 |
| 在线歌姬 | 初音未来、镜音铃、镜音连、歌爱雪、IA、鸣花姬、鸣花尊、洛天依、星尘、诗岸各有独立 ID。点播放时按固定的发布方 HTTPS 地址请求公开片段；仅在试听窗的内存中解码，最长 30 秒，关闭或切换即释放。歌谱交给厂商编辑器，由已授权的声库生成独唱 WAV，再回填。 |

`Track.SingerID` 在人声谱上是目标，在关联音频上是该次演唱的来源。`ReturnOf` 指向原始歌谱。重唱会保留并静音旧人声，不改变商业目标。已有本地合成时修改音高、节奏或歌词会切回源轨试听；导入的外部干声不会自动重合成。IA 的 VoiSona 试唱限前 10 秒且不可导出。未在任何商业声库授权下联调；试用入口和兼容条件以厂商页面为准。

可直接导入单声部清唱 MP3，也可导入从歌曲分出的主唱 WAV。识别会保留音高曲线并生成能编辑的音符。歌词需要填写或校对，当前不从整首混音里分离主唱，也不从音频自动识别歌词。

## 代码导览

- `desk`：MyGo 原生 UI、钢琴卷帘、时间轴、歌词、检查器、混音器、历史与 A/B。`main.go` 接受可选的 .hum 路径。`artwork` 保留图标与内置导唱插画的 SVG 母版。
- `music`：480 PPQ 乐谱、音符与包络、单音 YIN 识别、鼓点分析、和弦动态规划、规则编曲和段落操作。录音缓冲不可变，撤销快照共用它们。
- `engine`：播放与离线混音共用渲染流，含乐器、共振峰导唱、压缩、声像与混响。录音使用 MyGo audiocapture。仅按用户操作打开输入设备。
- `singers`：在线名单、试用与试听连接；本地声库验证、分句、音高控制与音频对齐。`native/sinsy` 使用上游 Sinsy / HTS；`native/chiaki` 调用本地 ONNX Runtime。
- `storage`：.hum 为 ZIP，含 `project.json` 与按素材 ID 保存的原始小端 float32 音频。支持 MIDI、MusicXML 双向，WAV 混音与分轨，歌词、参数、USTX 和特定歌手的 SVP 导出。MP3 调用本机 FFmpeg。交换格式不携带声库安装或授权。
- `cmd/examples`：用与正式程序相同的工程及导出代码制作示例。

## 验证

常规 `go test ./...` 使用 MyGo 的无窗口测试器。录音测试使用合成输入；不会去采集真人麦克风。Windows x64 上有声库组件时会真实合成、取消并校验音频。可指定发行包的声库绝对路径，检查独立部署：

```powershell
$env:HUM_TEST_VOICE = (Resolve-Path '.\build\windows-amd64\voices\NIT-F001').Path
$env:HUM_TEST_MANDARIN = (Resolve-Path '.\build\windows-amd64\voices\CHiAKi').Path
go test -count=1 -run 'TestSingInEditor|TestMandarinInEditor|TestSwitchVoiceTargets|TestMonophonicMP3' ./desk
```

以下检查按需启用真实网络和 Windows 声音输出，测试只将当前测试进程播放器静音。`HUM_TEST_SHOTS` 可选，填写已存在的绝对目录便可存下工作台渲染图。

```powershell
$env:HUM_ONLINE = '1'
$env:HUM_AUDIO = '1'
go test -count=1 -v -run 'TestPublisherPlaybackDevice|TestLocalDevice' ./desk
```

样例与测试的识别数仅对应合成的单声部示范哼唱。编曲助手是本地音乐规则，不是云端大模型。当前未实现 VST3 宿主、复调音源分离或多段变速编辑。

## 声库与许可

真人原哼：《woman humming》——[PSsoundproject](https://freesound.org/people/PSsoundproject/sounds/183565/)，[CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)。完整 WAV 来自 [FSD50K](https://zenodo.org/records/4060432) 的 dev 集（183565），通过 [Fhrozen 镜像](https://huggingface.co/datasets/Fhrozen/FSD50k) 获取。工程使用开头 9.600 秒，旋律经校对并填入新的普通话歌词。

普通话：**Vocal: CHiAKi (DiffSinger)** v1.8.1，[千亚纪使用条款](https://chiaki.ch/character/chiaki#chiaki-terms)。便携版内嵌未修改的声学模型和说话人嵌入；拼音参数表来自原声库字典。发布作品请署名；有该人声的 WAV / MP3 导出已写入署名。声库条款、声码器许可与 ONNX Runtime 许可保存在 `voices/CHiAKi`。

[NIT SONG070 F001](https://hts.sp.nitech.ac.jp/) © 2004–2015 Nagoya Institute of Technology, Department of Computer Science / HTS Working Group，按 [CC BY 3.0](https://creativecommons.org/licenses/by/3.0/) 提供，声库本体未修改。示例的日语演唱由此声库合成并经音高、力度和采样率处理。Sinsy / HTS Engine 及声库来自 [pysinsy 0.0.5](https://pypi.org/project/pysinsy/0.0.5/) 源码发行包。请保留 [第三方许可](THIRD_PARTY_NOTICES.txt) 与声库中的 COPYING。未附商业音源、试听录音或 FFmpeg。

