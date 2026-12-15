package main

import (
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

func main() {
	if err := generate("assets/art/app-icon.jpeg", "."); err != nil {
		log.Fatal(err)
	}
}

func generate(source, out string) error {
	f, err := os.Open(source)
	if err != nil {
		return err
	}
	defer f.Close()
	icon, err := jpeg.Decode(f)
	if err != nil {
		return err
	}
	if icon.Bounds().Dx() != icon.Bounds().Dy() || icon.Bounds().Dx() < 1024 {
		return errors.New("use a square app icon of at least 1024 pixels")
	}

	write := func(name string, size, artwork int) error {
		path := filepath.Join(out, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		img := image.NewRGBA(image.Rect(0, 0, size, size))
		rect := img.Bounds().Inset((size - artwork) / 2)
		draw.CatmullRom.Scale(img, rect, icon, icon.Bounds(), draw.Src, nil)
		file, err := os.Create(path)
		if err != nil {
			return err
		}
		return errors.Join(png.Encode(file, img), file.Close())
	}

	if err := write("mobile/ios/s30/Assets.xcassets/AppIcon.appiconset/app-icon.png", 1024, 1024); err != nil {
		return err
	}
	if err := write("desktop/s30.png", 256, 256); err != nil {
		return err
	}
	for density, size := range map[string]int{"mdpi": 48, "hdpi": 72, "xhdpi": 96, "xxhdpi": 144, "xxxhdpi": 192} {
		dir := "mobile/android/app/src/main/res/mipmap-" + density
		if err := write(dir+"/ic_launcher.png", size, size); err != nil {
			return err
		}
		// Keep the artwork in the central 72 dp of the 108 dp layer.
		if err := write(dir+"/ic_launcher_foreground.png", size*108/48, size*72/48); err != nil {
			return err
		}
	}
	return nil
}
