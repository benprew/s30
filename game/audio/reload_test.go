package audio

import "testing"

func TestAudioManagerReloadClearsCachesAndStopsBGM(t *testing.T) {
	am := &AudioManager{
		currentBGM:    BGMTitle,
		sfxBytes:      map[SFX][]byte{SFXClick: {1, 2, 3}},
		footstepBytes: map[TerrainColor][2][]byte{TerrainColorGreen: {{1}, {2}}},
		birdBytes:     map[TerrainColor][][]byte{TerrainColorGreen: {{3}}},
		landBytes:     map[TerrainColor][][]byte{TerrainColorGreen: {{4}}},
		ambientCache:  map[string][]byte{"audio/sfx/dungeon_amb_1.ogg": {5}},
	}

	am.Reload()

	if am.currentBGM != BGMNone {
		t.Fatalf("currentBGM = %v, want BGMNone", am.currentBGM)
	}
	if len(am.sfxBytes) != 0 || len(am.footstepBytes) != 0 || len(am.birdBytes) != 0 || len(am.landBytes) != 0 || len(am.ambientCache) != 0 {
		t.Fatalf("expected all audio caches to be cleared after Reload")
	}
}
