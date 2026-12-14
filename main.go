package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"humstudio/desk"
	"humstudio/music"
	"humstudio/storage"
	"log"
	"os"
)

func main() {
	mygo.App.SetName("Hum Studio")
	mygo.Theme.SetSource(mygo.ThemeDark)
	mygo.App.WhenReady(func() {
		var p *music.Project
		path := ""
		var openError error
		if len(os.Args) > 1 {
			if q, err := storage.Load(os.Args[1]); err == nil {
				p = q
				path = os.Args[1]
			} else {
				openError = err
			}
		}
		if p == nil {
			p = desk.OpeningHumanDemo()
		}
		d := desk.New(p, path)
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Hum Studio · " + p.Title, Width: 1512, Height: 936, MinWidth: 1040, MinHeight: 670,
			StateKey: "hum-studio-main", TitleBarStyle: mygo.TitleBarHidden,
			BackgroundColor: "#17191f", Content: ui.View(d.View),
		})
		d.Attach(w, openError)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
