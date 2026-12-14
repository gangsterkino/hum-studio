// Package singers describes the official audition sources and score handoff
// routes. The project stores a stable ID, never a URL, a credential or a model.
package singers

import "strings"

type Singer struct {
	ID, Name, Native, Alias, Code, Color  string
	Language, Edition, Editor             string
	Product, EditorPage, Trial, TrialText string
	Source, Title, SourcePage             string
	media                                 string
}

const (
	yamaha    = "https://www.vocaloid.com/en/products/show/"
	audioBase = "https://vocaloid-net.s3.ap-northeast-1.amazonaws.com/assets/sound_files/"
	vocab     = "https://www.vocaloid.com/en/vocaloid7/trial/"
	sonic     = "https://sonicwire.com/product/"
	piano     = sonic + "virtualsinger/special/rinlennt"
	voices    = "https://dreamtonics.com/zh-CN/voices/"
	karen     = "https://karent.jp/album/5302"
)

// The three KARENT entries are public, solo song excerpts, not demonstrations
// of a specific engine version. Keep their credits separate from bank editions.
var Catalog = []Singer{
	{
		ID: "miku", Name: "初音未来", Native: "Hatsune Miku", Alias: "初音ミク 初音未來 miku NT V6 VOCALOID 英语", Code: "MI", Color: "#59E0CC",
		Language: "日语", Edition: "初音ミク NT Ver.2 · Original++", Editor: "Piapro Studio NT2",
		Product: sonic + "virtualsinger/special/mikunt", Trial: sonic + "C7313", TrialText: "NT 版试用 39 天，含独立编辑器。另有 V6 版试用 31 天，需另装编辑器。",
		Source: "KARENT", Title: "返品不可  /  錦 feat. 初音ミク", SourcePage: karen, media: "https://cdn.karent.jp/mp3_a/7l/7ldveotbsw13da8y.mp3",
	},
	{
		ID: "rin", Name: "镜音铃", Native: "Kagamine Rin", Alias: "鏡音リン 镜音双子 镜音玲 鏡音鈴", Code: "RI", Color: "#FFCF6C",
		Language: "日语", Edition: "鏡音リン NT · Original+", Editor: "Piapro Studio NT2",
		Product: piano, Trial: sonic + "C8292", TrialText: "双子共用 14 天试用包，含独立编辑器。",
		Source: "KARENT", Title: "ミイラトリガー  /  錦 feat. 鏡音リン", SourcePage: karen, media: "https://cdn.karent.jp/mp3_a/is/is9bmqbecywf3szs.mp3",
	},
	{
		ID: "len", Name: "镜音连", Native: "Kagamine Len", Alias: "鏡音レン 镜音双子 镜音莲 鏡音連", Code: "LE", Color: "#F6A966",
		Language: "日语", Edition: "鏡音レン NT · Original+", Editor: "Piapro Studio NT2",
		Product: piano, Trial: sonic + "C8292", TrialText: "双子共用 14 天试用包，含独立编辑器。",
		Source: "KARENT", Title: "大番狂せ  /  錦 feat. 鏡音レン", SourcePage: karen, media: "https://cdn.karent.jp/mp3_a/ol/olakbe8ox6jatwps.mp3",
	},
	{
		ID: "yuki", Name: "歌爱雪", Native: "Kaai Yuki", Alias: "歌愛ユキ 歌愛雪 歌爱尤纪", Code: "YU", Color: "#FF898D",
		Language: "日语", Edition: "歌愛ユキ V4 Natural", Editor: "VOCALOID",
		Product: "https://www.ah-soft.com/vocaloid/yuki/", EditorPage: vocab, Trial: "https://www.ah-soft.com/trial/vocaloid4_yuki.html", TrialText: "声库 14 天试用，仅供评估。编辑器另装。",
		Source: "VOCALOID SHOP", Title: "Kaai Yuki Natural  /  AHS", SourcePage: yamaha + "v4l_kaai_yuki_natural_en", media: audioBase + "048911b77a3bb8404a909122b331d274/yuki.mp3",
	},
	{
		ID: "ia", Name: "IA", Native: "ARIA ON THE PLANETES", Alias: "イア", Code: "IA", Color: "#F1B2E3",
		Language: "日语", Edition: "IA · VoiSona / VOCALOID3", Editor: "VoiSona / VOCALOID",
		Product: yamaha + "v3l_ia_en", EditorPage: "https://voisona.com/song/download/",
		Trial: "https://voisona.com/song/artist/ia_ja_JP/", TrialText: "VoiSona 版注册后可试唱开头 10 秒，试唱不能导出干声。",
		Source: "VOCALOID SHOP", Title: "IA · VOCALOID3  /  1st PLACE", SourcePage: yamaha + "v3l_ia_en", media: audioBase + "96d46f4038267fe8b000d40a45cf1843/IA.mp3",
	},
	{
		ID: "hime", Name: "鸣花姬", Native: "MEIKA Hime", Alias: "鳴花ヒメ 鸣花双子 鸣花希梅 鳴花姬 鸣花姫", Code: "HI", Color: "#FF99C4",
		Language: "日语", Edition: "鳴花ヒメ V5", Editor: "VOCALOID 5 及以上",
		Product: yamaha + "v5vb_meika_hime_en", EditorPage: vocab,
		Source: "VOCALOID SHOP", Title: "MEIKA Hime  /  Gynoid", SourcePage: yamaha + "v5vb_meika_hime_en", media: audioBase + "ea8c720336f1ffa0b22a74183218e902/hime_fx_mp3.mp3",
	},
	{
		ID: "mikoto", Name: "鸣花尊", Native: "MEIKA Mikoto", Alias: "鳴花ミコト 鸣花双子 鸣花美琴 鳴花尊 鸣花命", Code: "MK", Color: "#84BAFF",
		Language: "日语", Edition: "鳴花ミコト V5", Editor: "VOCALOID 5 及以上",
		Product: yamaha + "v5vb_meika_mikoto_en", EditorPage: vocab,
		Source: "VOCALOID SHOP", Title: "MEIKA Mikoto  /  Gynoid", SourcePage: yamaha + "v5vb_meika_mikoto_en", media: audioBase + "97358107d3c5fb4d724e3759b248f931/mikoto_fx_mp3.mp3",
	},
	{
		ID: "luo", Name: "洛天依", Native: "Luo Tianyi", Alias: "洛天依 Vsinger luotianyi", Code: "TY", Color: "#90D6FA",
		Language: "中文", Edition: "洛天依 V5 · Normal", Editor: "VOCALOID 5 及以上",
		Product: yamaha + "v5l_tianyi_en", EditorPage: vocab,
		Source: "VOCALOID SHOP", Title: "洛天依  /  Normal", SourcePage: yamaha + "v5l_tianyi_en", media: audioBase + "050f1ed4dd36510833ce30d0783955d5/Luo%20Tianyi_Normal_withRev.mp3",
	},
	{
		ID: "stardust", Name: "星尘", Native: "Stardust Infinity", Alias: "星塵 xingchen 五维介质 平行四界", Code: "ST", Color: "#DFC3FF",
		Language: "中文", Edition: "星尘 Infinity · AI", Editor: "Synthesizer V Studio",
		Product: "https://quadimension.taobao.com/", EditorPage: voices,
		Source: "Dreamtonics", Title: "故事的最结尾  /  Default", SourcePage: voices, media: "https://resource.dreamtonics.com/demo-audio/stardust_gushi_Default.m4a",
	},
	{
		ID: "shian", Name: "诗岸", Native: "Shi'an", Alias: "詩岸 shian shi an 五维介质 平行四界", Code: "SH", Color: "#D8DD81",
		Language: "中文", Edition: "诗岸 · Std 标准版", Editor: "Synthesizer V Studio 1",
		Product: "https://quadimension.taobao.com/category-1463564851.htm", EditorPage: voices,
		Source: "Dreamtonics", Title: "诗岸  /  平行四界", SourcePage: voices, media: "https://dreamtonics.com/wp-content/uploads/2020/04/shian_MixDown.mp3",
	},
}

// The NT trials for Miku, Rin and Len all include a standalone editor.
// Keep the V6 alternative separate; its editor is not part of its trial.
const MikuV6Trial = sonic + "C9520"
const VocaloidTrial = vocab

// A duet is a score preset, not a third combined voice.
type Pair struct{ Name, First, Second string }

var Duets = []Pair{{"镜音双子", "rin", "len"}, {"鸣花双子", "hime", "mikoto"}}

func DuetFor(id string) (Pair, bool) {
	for _, p := range Duets {
		if id == p.First || id == p.Second {
			return p, true
		}
	}
	return Pair{}, false
}

func Lookup(id string) (Singer, bool) {
	for _, v := range Catalog {
		if v.ID == id {
			return v, true
		}
	}
	return Singer{}, false
}

func (v Singer) Match(query string) bool {
	s := strings.ToLower(strings.Join([]string{v.ID, v.Name, v.Native, v.Alias, v.Editor, v.Edition, v.Language}, " "))
	for _, part := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(s, part) {
			return false
		}
	}
	return true
}
