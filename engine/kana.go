package engine

import "strings"

// kanaPronunciation drives the local guide and the reading shown above
// lyrics. It has no effect on the text exported to a licensed voice editor.
var kana = func() map[rune]string {
	rows := [][2]string{
		{"あいうえお", "a i u e o"}, {"かきくけこ", "ka ki ku ke ko"},
		{"さしすせそ", "sa shi su se so"}, {"たちつてと", "ta chi tsu te to"},
		{"なにぬねの", "na ni nu ne no"}, {"はひふへほ", "ha hi fu he ho"},
		{"まみむめも", "ma mi mu me mo"}, {"やゆよ", "ya yu yo"},
		{"らりるれろ", "ra ri ru re ro"}, {"わゐゑをん", "wa i e o n"},
		{"がぎぐげご", "ga gi gu ge go"}, {"ざじずぜぞ", "za ji zu ze zo"},
		{"だぢづでど", "da ji zu de do"}, {"ばびぶべぼ", "ba bi bu be bo"},
		{"ぱぴぷぺぽ", "pa pi pu pe po"}, {"ぁぃぅぇぉゔ", "a i u e o vu"},
		{"ゃゅょっゎ", "ya yu yo tsu wa"},
	}
	m := map[rune]string{}
	for _, row := range rows {
		values := strings.Fields(row[1])
		for i, r := range []rune(row[0]) {
			m[r] = values[i]
		}
	}
	return m
}()

func kanaPronunciation(str string) string {
	letters := []rune(str)
	if len(letters) == 0 || len(letters) > 2 {
		return ""
	}
	for i, r := range letters {
		if r >= 'ァ' && r <= 'ヶ' {
			letters[i] = r - 0x60
		}
	}
	base := kana[letters[0]]
	if len(letters) == 1 || base == "" {
		return base
	}
	suffix := kana[letters[1]]
	if suffix == "" {
		return base
	}
	stem := strings.TrimRight(base, "aeiou")
	if stem == "sh" || stem == "ch" || stem == "j" {
		suffix = strings.TrimPrefix(suffix, "y")
	}
	if stem == "t" && letters[0] == 'て' && suffix == "i" {
		return "ti"
	}
	return stem + suffix
}
