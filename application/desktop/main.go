package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "nulo",
			Width:           1440,
			Height:          900,
			UseContentSize:  true,
			MinWidth:        880,
			MinHeight:       620,
			StateKey:        "nulo.desktop.main",
			TitleBarStyle:   mygo.TitleBarHidden,
			BackgroundColor: "#f5f5f5",
			Content:         ui.View(a.view),
		})
		a.win.OnClose(func(*mygo.CloseEvent) { a.closeBrowsers() })
		a.win.Invalidate()
	})
	err := mygo.App.Run()
	a.closeHost()
	if err != nil {
		log.Fatal(err)
	}
}
