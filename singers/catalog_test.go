package singers

import (
	"context"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"
)

func TestRoster(t *testing.T) {
	ids := []string{"miku", "rin", "len", "yuki", "ia", "hime", "mikoto", "luo", "stardust", "shian"}
	seen := map[string]bool{}
	for _, id := range ids {
		v, ok := Lookup(id)
		if !ok || v.Name == "" || v.Source == "" || seen[v.media] {
			t.Fatalf("missing or duplicated singer: %s", id)
		}
		seen[v.media] = true
		for _, x := range []string{v.Product, v.SourcePage, v.media, v.Trial, v.EditorPage} {
			if x == "" && (v.Trial == "" || v.EditorPage == "") {
				continue
			}
			u, err := url.Parse(x)
			if err != nil || u.Scheme != "https" || u.Host == "" {
				t.Fatal(id, x, err)
			}
		}
	}
	for term, want := range map[string][]string{"MIKU": {"miku"}, "镜音双子": {"rin", "len"}, "鸣花双子": {"hime", "mikoto"}, "中文": {"luo", "stardust", "shian"}, "詩岸": {"shian"}, "歌爱雪": {"yuki"}} {
		var ids []string
		for _, v := range Catalog {
			if v.Match(term) {
				ids = append(ids, v.ID)
			}
		}
		if !slices.Equal(ids, want) {
			t.Fatal(term, ids)
		}
	}
	if _, err := Preview(context.Background(), "https://example.org/"); err == nil {
		t.Fatal("unrecognized id allowed")
	}
}
func TestLiveAuditions(t *testing.T) {
	if os.Getenv("HUM_ONLINE") != "1" {
		t.Skip("set HUM_ONLINE=1 for publisher connectivity")
	}
	for _, v := range Catalog {
		t.Run(v.ID, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
			defer cancel()
			a, err := Preview(ctx, v.ID)
			if err != nil {
				t.Fatal(err)
			}
			if a.Sound.Duration() < time.Second || a.Sound.Duration() > 30*time.Second || slices.Max(a.Peaks[:]) < .95 {
				t.Fatal("invalid clip")
			}
			t.Log(v.Name, v.Source, a.Sound.Duration())
		})
	}
}
