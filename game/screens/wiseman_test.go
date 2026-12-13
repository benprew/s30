package screens

import (
	"image"
	"strings"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

func TestWisemanStoryClickUsesViewport(t *testing.T) {
	s := &WisemanScreen{State: WisemanStateStory}
	var got image.Rectangle

	clicked := s.storyClicked(1280, 720, func(bounds image.Rectangle) bool {
		got = bounds
		return true
	})

	if !clicked {
		t.Fatal("expected story click to be handled")
	}
	if want := image.Rect(0, 0, 1280, 720); got != want {
		t.Fatalf("story click bounds = %v, want %v", got, want)
	}
}

// disableDeckQuestOffers makes the Wiseman never offer a deck-changing quest for
// the duration of a test, isolating the legacy boon/quest determineState paths
// from the (otherwise random) deck-quest offer.
func disableDeckQuestOffers(t *testing.T) {
	prev := deckQuestOfferChance
	deckQuestOfferChance = 0
	t.Cleanup(func() { deckQuestOfferChance = prev })
}

func TestWisemanStoryLinesFitOnScreen(t *testing.T) {
	fontFace := &text.GoTextFace{
		Source: fonts.MtgFont,
		Size:   24,
	}
	stories := LoadStories()
	for i, story := range stories {
		pages := PaginateText(story, fontFace, 290, wisemanMaxStoryHeight)
		for p, page := range pages {
			lines := strings.Split(page, "\n")
			maxY := wisemanTextStartY + (len(lines)-1)*wisemanLineSpacing + 27
			if maxY > 768 {
				t.Errorf("story %d page %d has %d lines reaching Y=%d (> 768)", i, p, len(lines), maxY)
			}
		}
	}
}

func TestWisemanStoryMultiPageNavigation(t *testing.T) {
	s := &WisemanScreen{
		State: WisemanStateStory,
		Pages: [][]string{
			{"Line 1", "Line 2"},
			{"Line 3", "Line 4"},
		},
		Page:      0,
		TextLines: []string{"Line 1", "Line 2"},
	}

	nextScreen, _, err := s.advanceStory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if nextScreen != screenui.WisemanScr {
		t.Errorf("expected to stay on WisemanScr on page 1, got %v", nextScreen)
	}
	if s.Page != 1 {
		t.Errorf("expected Page=1, got %d", s.Page)
	}
	if len(s.TextLines) != 2 || s.TextLines[0] != "Line 3" {
		t.Errorf("expected TextLines updated to page 1, got %v", s.TextLines)
	}

	nextScreen, _, err = s.advanceStory()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if s.Page != 1 {
		t.Errorf("expected Page to remain 1 on close, got %d", s.Page)
	}
	if nextScreen != screenui.CityScr {
		t.Errorf("expected to return to CityScr on last page, got %v", nextScreen)
	}
}

func TestLoadStories(t *testing.T) {
	stories := LoadStories()
	if len(stories) == 0 {
		t.Errorf("Expected stories, got none")
	}
	for i, story := range stories {
		if story == "" {
			t.Errorf("Story %d is empty", i)
		}
		if strings.Contains(story, "STARTBLOCK") || strings.Contains(story, "ENDBLOCK") {
			t.Errorf("Story %d contains delimiters", i)
		}
		if strings.Contains(story, "%") {
			t.Errorf("Story %d contains an unimplemented placeholder", i)
		}
	}
}

func TestGrantBoonBonusLife(t *testing.T) {
	city := &domain.City{WisemanBoon: domain.BoonBonusLife}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player}

	s.grantBoon()

	if player.BonusDuelLife != 2 {
		t.Errorf("Expected BonusDuelLife=2, got %d", player.BonusDuelLife)
	}
	if !city.BoonGranted {
		t.Error("Expected BoonGranted to be true")
	}
	if len(s.TextLines) == 0 {
		t.Error("Expected text lines to be set")
	}
}

func TestGrantBoonBonusCard(t *testing.T) {
	city := &domain.City{WisemanBoon: domain.BoonBonusCard}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player}

	s.grantBoon()

	if len(player.BonusDuelCards) != 1 {
		t.Errorf("Expected 1 bonus card, got %d", len(player.BonusDuelCards))
	}
	if !city.BoonGranted {
		t.Error("Expected BoonGranted to be true")
	}
}

func TestGrantBoonBonusCardRespectsAvailability(t *testing.T) {
	origCards := domain.CARDS
	t.Cleanup(func() { domain.CARDS = origCards })

	disabled := &domain.Card{CardName: "Disabled Card", Availability: domain.AvailabilityDisabled}
	dungeonOnly := &domain.Card{CardName: "Dungeon Card", Availability: domain.AvailabilityDungeonOnly}
	enabled := &domain.Card{CardName: "Enabled Card", Availability: domain.AvailabilityEnabled}
	domain.CARDS = []*domain.Card{disabled, dungeonOnly, enabled}

	for range 20 {
		city := &domain.City{WisemanBoon: domain.BoonBonusCard}
		player := &domain.Player{}
		s := &WisemanScreen{City: city, Player: player}
		s.grantBoon()
		if len(player.BonusDuelCards) != 1 {
			t.Fatalf("got %d bonus cards, want 1", len(player.BonusDuelCards))
		}
		if player.BonusDuelCards[0] != enabled {
			t.Fatalf("got bonus card %q, want %q", player.BonusDuelCards[0].CardName, enabled.CardName)
		}
	}

	// When no eligible bonus cards exist, pickBoon omits BoonBonusCard and giveBonusCard grants none.
	domain.CARDS = []*domain.Card{disabled, dungeonOnly}
	city := &domain.City{WisemanBoon: domain.BoonBonusCard}
	for range 20 {
		if got := pickBoon(city, nil); got == domain.BoonBonusCard {
			t.Fatal("pickBoon offered BoonBonusCard when no eligible cards exist")
		}
	}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player}
	s.grantBoon()
	if len(player.BonusDuelCards) != 0 {
		t.Fatalf("granted %d bonus cards when none are eligible, want 0", len(player.BonusDuelCards))
	}
}

func TestGrantBoonEnemyDeckInfo(t *testing.T) {
	city := &domain.City{WisemanBoon: domain.BoonEnemyDeckInfo}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player}

	s.grantBoon()

	if !city.BoonGranted {
		t.Error("Expected BoonGranted to be true")
	}
	found := false
	for _, line := range s.TextLines {
		if strings.Contains(line, "deck") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected deck info in text, got: %v", s.TextLines)
	}
}

func TestBoonGrantedShowsStory(t *testing.T) {
	disableDeckQuestOffers(t)
	city := &domain.City{
		WisemanBoon:       domain.BoonBonusLife,
		BoonGranted:       true,
		QuestAvailableDay: 1,
	}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player}

	s.determineState()

	if s.State != WisemanStateStory {
		t.Errorf("Expected story state after boon granted, got %d", s.State)
	}
	if player.BonusDuelLife != 0 {
		t.Errorf("Should not grant boon again, BonusDuelLife=%d", player.BonusDuelLife)
	}
}

func TestQuestBoonUsesProposedQuest(t *testing.T) {
	disableDeckQuestOffers(t)
	targetCity := &domain.City{Name: "TargetVille"}
	originCity := &domain.City{
		Name:        "OriginVille",
		WisemanBoon: domain.BoonQuest,
		ProposedQuest: &domain.Quest{
			Type:          domain.QuestTypeDelivery,
			TargetCity:    targetCity,
			DaysRemaining: 25,
			Reward:        domain.QuestReward{Cards: 1, CardColor: domain.ColorAny},
		},
	}
	player := &domain.Player{}
	s := &WisemanScreen{City: originCity, Player: player}

	s.determineState()

	if s.State != WisemanStateOffer {
		t.Errorf("Expected offer state, got %d", s.State)
	}
	if s.ProposedQuest != originCity.ProposedQuest {
		t.Error("Expected to reuse stored proposed quest")
	}
}

func TestBoonTypeIsQuest(t *testing.T) {
	if !domain.BoonQuest.IsQuest() {
		t.Error("BoonQuest.IsQuest() should return true")
	}
	if domain.BoonBonusLife.IsQuest() {
		t.Error("BoonBonusLife.IsQuest() should return false")
	}
	if domain.BoonNone.IsQuest() {
		t.Error("BoonNone.IsQuest() should return false")
	}
}

func TestActiveQuestUnrelatedCityGrantsBoon(t *testing.T) {
	disableDeckQuestOffers(t)
	otherCity := &domain.City{
		Name:              "OtherTown",
		WisemanBoon:       domain.BoonBonusLife,
		QuestAvailableDay: 1,
	}
	player := &domain.Player{
		ActiveQuests: []*domain.Quest{{
			Type:          domain.QuestTypeDelivery,
			TargetCity:    &domain.City{Name: "TargetTown"},
			DaysRemaining: 10,
		}},
	}
	s := &WisemanScreen{City: otherCity, Player: player}

	granted := false
	for range 100 {
		otherCity.BoonGranted = false
		s.determineState()
		if otherCity.BoonGranted {
			granted = true
			break
		}
	}

	if !granted {
		t.Error("Expected boon to be granted at unrelated city while on quest")
	}
}

func TestQuestBoonSkippedWhenAtQuestCapacity(t *testing.T) {
	disableDeckQuestOffers(t)
	city := &domain.City{
		Name:        "SomeCity",
		WisemanBoon: domain.BoonQuest,
	}
	player := &domain.Player{}
	// Fill every quest slot so the city cannot offer its quest boon.
	for range domain.MaxActiveQuests {
		player.AddQuest(&domain.Quest{Type: domain.QuestTypeActionTracker})
	}
	s := &WisemanScreen{City: city, Player: player}

	s.determineState()

	if s.State != WisemanStateStory {
		t.Errorf("Expected story when quest boon city visited at capacity, got %d", s.State)
	}
}

func TestPrepareQuestOfferTextActionHasFlavor(t *testing.T) {
	s := &WisemanScreen{}
	q := &domain.Quest{
		Type:          domain.QuestTypeActionTracker,
		ID:            "cast_blue",
		Title:         "Spells of the Deep",
		Description:   "Cast 25 blue spells",
		DaysRemaining: 25,
		Reward:        domain.QuestReward{Gold: 100},
	}

	s.prepareQuestOfferText(q)

	joined := strings.Join(s.TextLines, "\n")
	if !strings.Contains(joined, "Cast 25 blue spells.") {
		t.Errorf("expected objective in text, got: %v", s.TextLines)
	}
	if !strings.Contains(joined, "Accept the Quest?") {
		t.Errorf("expected accept prompt, got: %v", s.TextLines)
	}
	if len(questFlavor[q.ID]) == 0 {
		t.Fatalf("test precondition: expected bespoke flavor for %q", q.ID)
	}
	for _, line := range questFlavor[q.ID] {
		if !strings.Contains(joined, line) {
			t.Errorf("expected flavor line %q in text, got: %v", line, s.TextLines)
		}
	}
}

func TestPrepareQuestOfferTextConstraintHasFlavor(t *testing.T) {
	s := &WisemanScreen{}
	q := &domain.Quest{
		Type:          domain.QuestTypeDeckConstraint,
		ID:            "mono_color_win",
		Title:         "Purity of Purpose",
		Description:   "Win a duel with a mono-color deck",
		DaysRemaining: 20,
		Reward:        domain.QuestReward{Gold: 100, Cards: 1, CardColor: domain.ColorAny},
	}

	s.prepareQuestOfferText(q)

	joined := strings.Join(s.TextLines, "\n")
	if !strings.Contains(joined, "Win a duel with a mono-color deck.") {
		t.Errorf("expected objective in text, got: %v", s.TextLines)
	}
	if !strings.Contains(joined, "Edit your deck before you duel.") {
		t.Errorf("expected deck-edit hint, got: %v", s.TextLines)
	}
	for _, line := range questFlavor[q.ID] {
		if !strings.Contains(joined, line) {
			t.Errorf("expected flavor line %q in text, got: %v", line, s.TextLines)
		}
	}
}

func TestQuestFlavorLinesFallBackToTitle(t *testing.T) {
	q := &domain.Quest{
		Type:  domain.QuestTypeActionTracker,
		ID:    "made_up_quest_with_no_flavor",
		Title: "An Untold Trial",
	}

	lines := questFlavorLines(q)

	if len(lines) == 0 {
		t.Fatal("expected fallback flavor lines, got none")
	}
	if !strings.Contains(strings.Join(lines, "\n"), q.Title) {
		t.Errorf("expected fallback to mention title %q, got: %v", q.Title, lines)
	}
}

func TestEveryQuestDefHasFlavor(t *testing.T) {
	for _, def := range domain.QuestDefList() {
		if len(questFlavor[def.ID]) == 0 {
			t.Errorf("quest %q has no flavor text", def.ID)
		}
	}
}

func TestQuestFlavorLinesAreCopied(t *testing.T) {
	q := &domain.Quest{Type: domain.QuestTypeActionTracker, ID: "cast_blue"}

	first := questFlavorLines(q)
	first[0] = "mutated"
	second := questFlavorLines(q)

	if second[0] == "mutated" {
		t.Error("questFlavorLines returned a slice aliasing the shared flavor map")
	}
}

func TestRandomRogueNameRespectsMaxLevel(t *testing.T) {
	for _, maxLevel := range []int{1, 3, 5, 8} {
		for range 50 {
			name := randomRogueName(maxLevel)
			rogue, ok := domain.Rogues[name]
			if !ok {
				t.Fatalf("randomRogueName returned unknown rogue %q", name)
			}
			if rogue.Level <= 0 || rogue.Level > maxLevel {
				t.Fatalf("randomRogueName(%d) returned %q with level %d, want 1..%d",
					maxLevel, name, rogue.Level, maxLevel)
			}
		}
	}
}

func TestRandomRogueNameFallsBackBelowLowestLevel(t *testing.T) {
	name := randomRogueName(0)
	if _, ok := domain.Rogues[name]; !ok {
		t.Fatalf("randomRogueName(0) returned unknown rogue %q", name)
	}
}

func TestAcceptDeliveryStartsCityQuestCooldown(t *testing.T) {
	city := &domain.City{Name: "QuestTown", WisemanBoon: domain.BoonQuest}
	proposed := &domain.Quest{Type: domain.QuestTypeDelivery, TargetCity: &domain.City{Name: "Target"}}
	city.ProposedQuest = proposed
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player, ProposedQuest: proposed}

	s.acceptQuest()

	if len(player.ActiveQuests) != 1 || player.ActiveQuests[0] != proposed {
		t.Fatalf("expected delivery quest to be added, have %d", len(player.ActiveQuests))
	}
	if city.BoonGranted || city.ProposedQuest != nil || city.QuestAvailableDay != 3 {
		t.Error("accepting a city quest should start its cooldown without consuming a gift")
	}
}

func TestCityQuestTakesPrecedenceOverDeckQuest(t *testing.T) {
	prev := deckQuestOfferChance
	deckQuestOfferChance = 1.0
	t.Cleanup(func() { deckQuestOfferChance = prev })

	player := &domain.Player{}
	level, err := world.NewLevelWithSeed(player, 42)
	if err != nil {
		t.Fatalf("failed to create level: %v", err)
	}

	city := &domain.City{
		Name:        "QuestCity",
		WisemanBoon: domain.BoonQuest,
	}
	s := &WisemanScreen{City: city, Player: player, Level: level}

	s.determineState()

	if s.State != WisemanStateOffer {
		t.Fatalf("expected WisemanStateOffer, got %d", s.State)
	}
	if s.ProposedQuest == nil {
		t.Fatal("expected ProposedQuest to be set")
	}
	if s.ProposedQuest.Type != domain.QuestTypeDelivery && s.ProposedQuest.Type != domain.QuestTypeDefeatEnemy {
		t.Fatalf("expected city quest (delivery/defeat), got deck quest type %v", s.ProposedQuest.Type)
	}
}

func TestPickBoonExcludesCityQuests(t *testing.T) {
	city := &domain.City{Name: "TestCity"}
	for range 100 {
		if pickBoon(city, nil) == domain.BoonQuest {
			t.Fatal("city quests must be independent of Wiseman gifts")
		}
	}
}

func TestCityQuestSurvivesFullQuestSlots(t *testing.T) {
	disableDeckQuestOffers(t)
	player := &domain.Player{}
	for range domain.MaxActiveQuests {
		if !player.AddQuest(&domain.Quest{Type: domain.QuestTypeActionTracker}) {
			t.Fatal("failed to fill quest slots")
		}
	}
	level, err := world.NewLevelWithSeed(player, 42)
	if err != nil {
		t.Fatalf("failed to create level: %v", err)
	}

	city := &domain.City{Name: "QuestCity"}
	NewCityScreen(city, player, level)
	city.BoonGranted = true

	s := &WisemanScreen{City: city, Player: player, Level: level}
	s.determineState()
	if s.State != WisemanStateStory || s.ProposedQuest != nil {
		t.Fatal("expected a story without a quest offer while quest slots are full")
	}
	if city.QuestAvailableDay != 0 {
		t.Fatal("full quest slots must not start the city quest cooldown")
	}

	player.RemoveQuest(player.ActiveQuests[0])
	NewCityScreen(city, player, level)
	s = &WisemanScreen{City: city, Player: player, Level: level}
	s.determineState()
	if s.State != WisemanStateOffer || s.ProposedQuest == nil {
		t.Fatal("expected a city quest offer after a quest slot becomes free")
	}
	if s.ProposedQuest.Type != domain.QuestTypeDelivery && s.ProposedQuest.Type != domain.QuestTypeDefeatEnemy {
		t.Fatalf("expected a city quest, got type %v", s.ProposedQuest.Type)
	}
	if !city.BoonGranted {
		t.Fatal("offering a quest must preserve the spent gift state")
	}
}

// The quest list draws a quest by its title, so a quest built without one shows up
// as a blank row (#48). The wording comes from the original's own quest strings,
// "Take letter to %s" and "Defeat the %s" in Advstrings.txt.
func TestGeneratedQuestsCarryTitles(t *testing.T) {
	target := &domain.City{Name: "TargetVille"}
	delivery := newDeliveryQuest(target, domain.QuestReward{Gold: 100})
	if delivery.Title == "" {
		t.Error("delivery quest has no title")
	}
	if !strings.Contains(delivery.Title, target.Name) {
		t.Errorf("delivery title %q does not name the target city", delivery.Title)
	}
	if delivery.DaysRemaining <= 0 {
		t.Errorf("delivery quest has no deadline: %d", delivery.DaysRemaining)
	}

	defeat := newDefeatQuest("Goblin Warlord", domain.QuestReward{Gold: 100})
	if defeat.Title == "" {
		t.Error("defeat quest has no title")
	}
	if !strings.Contains(defeat.Title, "Goblin Warlord") {
		t.Errorf("defeat title %q does not name the enemy", defeat.Title)
	}
	if defeat.DaysRemaining <= 0 {
		t.Errorf("defeat quest has no deadline: %d", defeat.DaysRemaining)
	}
}

func TestGrantBoonDungeonClue(t *testing.T) {
	d := &domain.Dungeon{
		Name:            "Ember Spire",
		Difficulty:      domain.DungeonDifficultyHard,
		Color:           domain.ColorRed,
		MapTile:         image.Pt(5, 6),
		RestrictedCards: []*domain.Card{{CardName: "Black Lotus"}},
	}
	domain.PopulateDungeonClues(d, "Kurkesh Keep", "East")

	city := &domain.City{Name: "Kurkesh Keep", X: 2, Y: 6, WisemanBoon: domain.BoonDungeonClue}
	level := &world.Level{Dungeons: []*domain.Dungeon{d}}
	player := &domain.Player{}
	s := &WisemanScreen{City: city, Player: player, Level: level}

	s.grantBoon()

	if !city.BoonGranted {
		t.Error("expected BoonGranted to be true")
	}
	if !d.HasAnyClue() {
		t.Error("expected Wiseman dungeon clue boon to reveal a clue")
	}
	joined := strings.Join(s.TextLines, " ")
	if !strings.Contains(joined, "Ember Spire") {
		t.Errorf("expected dungeon name in wiseman text, got %v", s.TextLines)
	}
}

func TestPickBoonIncludesDungeonClueWhenUnrevealedCluesExist(t *testing.T) {
	d := &domain.Dungeon{Name: "Sunken Vault", Difficulty: domain.DungeonDifficultyEasy, Color: domain.ColorBlue}
	domain.PopulateDungeonClues(d, "Town", "North")
	level := &world.Level{Dungeons: []*domain.Dungeon{d}}
	city := &domain.City{Name: "Town"}

	seenClue := false
	for range 200 {
		if pickBoon(city, level) == domain.BoonDungeonClue {
			seenClue = true
			break
		}
	}
	if !seenClue {
		t.Error("expected pickBoon to offer BoonDungeonClue when unrevealed dungeon clues exist")
	}
}

