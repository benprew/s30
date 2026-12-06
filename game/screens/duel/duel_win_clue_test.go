package duel

import (
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/screens/minimap"
	"github.com/benprew/s30/game/ui/screenui"
)

func TestDuelWinTakeClueTradesWonCardsForDungeonClue(t *testing.T) {
	card := domain.CARDS[0]
	owned := card.Printing("")
	player := &domain.Player{
		Character: domain.Character{CardCollection: domain.NewCardCollection()},
	}
	player.CardCollection.AddPrinting(owned, 1)

	d := &domain.Dungeon{
		Name:            "Whispering Crypt",
		Difficulty:      domain.DungeonDifficultyMedium,
		Color:           domain.ColorBlack,
		MapTile:         image.Pt(8, 9),
		RestrictedCards: []*domain.Card{card},
	}
	domain.PopulateDungeonClues(d, "Azar Haven", "North")

	reward := domain.DuelReward{
		Cards:      []*domain.Card{card},
		OwnedCards: []*domain.OwnedCard{owned},
		Gold:       50,
	}
	s := NewWinDuelScreen(player, reward, nil)
	s.SetClueOffer(d)

	if s.clueBtn == nil {
		t.Fatal("expected Take Dungeon Clue button when clue offer is set")
	}
	if s.doneBtn.ButtonText.Text != "Take Cards" {
		t.Errorf("done button text = %q, want Take Cards", s.doneBtn.ButtonText.Text)
	}

	nextName, nextScr := s.takeClueOffer()

	if !d.HasAnyClue() {
		t.Fatal("expected dungeon clue to be revealed")
	}
	if nextName != screenui.DungeonClueScr {
		t.Fatalf("nextName = %v, want DungeonClueScr", nextName)
	}
	if _, ok := nextScr.(*minimap.DungeonClueScreen); !ok {
		t.Fatalf("nextScr type = %T, want *minimap.DungeonClueScreen", nextScr)
	}
	if player.NumCards() != 0 {
		t.Errorf("taking dungeon clue should trade away won cards, player still has %d", player.NumCards())
	}
	if s.clueBtn != nil {
		t.Error("expected clue button to clear after taking clue")
	}
}

func TestDuelWinTakeCardsDeprioritizesOfferedDungeon(t *testing.T) {
	card := domain.CARDS[0]
	owned := card.Printing("")
	player := &domain.Player{
		Character: domain.Character{CardCollection: domain.NewCardCollection()},
	}
	player.CardCollection.AddPrinting(owned, 1)

	d := &domain.Dungeon{Name: "Sunken Vault", Difficulty: domain.DungeonDifficultyEasy, Color: domain.ColorBlue}
	domain.PopulateDungeonClues(d, "Bakur Spire", "West")

	reward := domain.DuelReward{
		Cards:      []*domain.Card{card},
		OwnedCards: []*domain.OwnedCard{owned},
	}
	s := NewWinDuelScreen(player, reward, nil)
	s.SetClueOffer(d)

	s.declineClueOffer()

	if d.HasAnyClue() {
		t.Error("declining clue must not reveal a clue")
	}
	if !d.ClueDeprioritized {
		t.Error("declining clue must deprioritize this dungeon for the next offer")
	}
	if player.NumCards() != 1 {
		t.Errorf("player should keep won cards, have %d", player.NumCards())
	}
}
