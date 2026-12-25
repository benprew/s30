package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime"
	"runtime/pprof"
	"strings"

	rdebug "runtime/debug"

	"github.com/benprew/s30/game"
	"github.com/benprew/s30/game/bugreport"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/world"
	"github.com/benprew/s30/internal/pprofutil"
	"github.com/benprew/s30/logging"
	"github.com/hajimehoshi/ebiten/v2"
)

func writeProfile(name, profileName string, gc bool) error {
	if name == "" {
		return nil
	}
	if gc {
		runtime.GC()
	}
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	profile := pprof.Lookup(profileName)
	if profile == nil {
		return fmt.Errorf("profile %q is unavailable", profileName)
	}
	return profile.WriteTo(f, 0)
}

func main() {
	verbose := flag.String("v", "", "enable verbose logging for subsystems (comma-separated: mtg,world,duel)")
	pprofAddr := flag.String("pprof", "", "enable pprof HTTP server at the given listen address, e.g. 127.0.0.1:6060")
	cpuprofile := flag.String("cpuprofile", "", "write CPU profile to file on exit")
	memprofile := flag.String("memprofile", "", "write retained heap profile to file on exit")
	allocprofile := flag.String("allocprofile", "", "write cumulative allocation profile to file on exit")
	memProfileRate := flag.Int("memprofilerate", runtime.MemProfileRate, "bytes allocated per heap-profile sample (1 records every allocation)")
	debug := flag.Bool("debug", false, "use the debug burn deck and start enemies at 1 life")
	showOpponentHand := flag.Bool("show-opponent-hand", false, "reveal the opponent's hand")
	headless := flag.Bool("headless", false, "run without opening a visible window")
	modFlag := flag.String("mod", "", "activate a mod by ID, .zip file, or directory path")
	flag.Parse()

	if *verbose != "" {
		for s := range strings.SplitSeq(*verbose, ",") {
			logging.Enable(logging.Subsystem(strings.TrimSpace(s)))
		}
	}

	if *memprofile != "" || *allocprofile != "" {
		runtime.MemProfileRate = *memProfileRate
	}

	if *cpuprofile != "" {
		f, err := os.Create(*cpuprofile)
		if err != nil {
			log.Fatalf("Failed to create CPU profile: %v", err)
		}
		if err := pprof.StartCPUProfile(f); err != nil {
			log.Fatalf("Failed to start CPU profile: %v", err)
		}
		defer f.Close()
		defer pprof.StopCPUProfile()
	}

	pprofLn, err := pprofutil.Start(*pprofAddr, log.Printf)
	if err != nil {
		log.Fatal(err)
	}
	if pprofLn != nil {
		defer pprofLn.Close()
	}

	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		setWindowIcon()
	}
	ebiten.SetWindowTitle("Shandalar 30")
	// ebiten.SetWindowSize(1024, 768)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	// ebiten.SetFullscreen(true)
	if *headless {
		ebiten.SetWindowVisible(false)
	} else {
		ebiten.MaximizeWindow()
	}

	domain.ConfigureCardImagePersistence("")
	g, err := game.NewGameWithOptions(game.Options{
		Debug:            *debug,
		ShowOpponentHand: *showOpponentHand,
		Mod:              *modFlag,
	})
	if err != nil {
		log.Fatal(err)
	}
	registerSaveLifecycle(g)

	defer func() {
		if r := recover(); r != nil {
			var lvl *world.Level
			defer func() { _ = recover() }()
			if g != nil {
				lvl = g.Level()
			}
			bugreport.HandleCrash(lvl, "Main", g, r, rdebug.Stack())
			panic(r)
		}
	}()

	options := &ebiten.RunGameOptions{X11ClassName: "S30", X11InstanceName: "s30"}
	if err = ebiten.RunGameWithOptions(g, options); err != nil && err != ebiten.Termination {
		log.Fatal(err)
	}

	if err := writeProfile(*allocprofile, "allocs", false); err != nil {
		log.Fatalf("Failed to write allocation profile: %v", err)
	}
	if err := writeProfile(*memprofile, "heap", true); err != nil {
		log.Fatalf("Failed to write heap profile: %v", err)
	}
}
