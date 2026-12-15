package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"log"

	"github.com/hajimehoshi/ebiten/v2"
)

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --manifest none --arch amd64,arm64 --icon desktop/s30.png
//go:embed desktop/s30.png
var windowIcon []byte

func setWindowIcon() {
	icon, err := png.Decode(bytes.NewReader(windowIcon))
	if err != nil {
		log.Printf("Cannot load the game icon: %v", err)
		return
	}
	ebiten.SetWindowIcon([]image.Image{icon})
}
