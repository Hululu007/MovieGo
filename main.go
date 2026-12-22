package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"moviego/internal/app"
	"moviego/internal/store"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	st, err := store.New(store.DefaultDir())
	if err != nil {
		log.Fatal(err)
	}
	var instance *app.App

	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		if instance != nil {
			instance.BringToFront()
		}
	})

	mygo.App.WhenReady(func() {
		resDir, _ := mygo.App.Path(mygo.PathResources)
		a, err := app.New(resDir, st)
		if err != nil {
			log.Fatal(err)
		}
		instance = a
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:             "MovieGo",
			Width:             1420,
			Height:            900,
			MinWidth:          1020,
			MinHeight:         660,
			StateKey:          "main",
			BackgroundColor:   "#0A0B11",
			TitleBarStyle:     mygo.TitleBarHidden,
			TitleBarHeight:    52,
			HideWindowButtons: true,
			Content:           ui.View(a.View),
		})
		a.SetWindow(win)
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if instance != nil {
			instance.Close()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
