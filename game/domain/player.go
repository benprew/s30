package domain

import (
	"fmt"
	"image"
	"maps"
	"math"
	"math/rand"
	"slices"
	"time"

	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/hajimehoshi/ebiten/v2"
)

type Player struct {
	Character
	CharacterInstance
	Name            string
	Gold            int
	Food            int
	MinDeckSize     int
	Amulets         map[ColorMask]int
	WorldMagics     []*WorldMagic
	ActiveDeck      int
	ActiveQuests    []*Quest // active quests (legacy delivery/defeat + deck-changing), up to MaxActiveQuests
	Days            int
	TimeAccumulator float64
	FoodAccumulator float64
	IsMale          bool
	BonusDuelLife   int
	BonusDuelCards  []*Card // One-time bonus cards that start in play in the next duel
	DungeonState    *DungeonState
}

const (
	TravelDistancePerDay   = 5000.0
	TravelDistancePerFood  = 450.0
	StarvationSpeedPenalty = 0.5

	DebugDrawHitbox = false
)

func NewPlayer(name string, visage *ebiten.Image, isM bool, difficulty Difficulty, color ColorMask) (*Player, error) {
	sprite, err := imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile("Ego_F.spr.png"))
	if err != nil {
		return nil, err
	}
	shadow, err := imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile("Sego_F.spr.png"))
	if err != nil {
		return nil, err
	}

	if isM {
		sprite, err = imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile("Ego_M.spr.png"))
		if err != nil {
			return nil, err
		}
		shadow, err = imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile("Sego_M.spr.png"))
		if err != nil {
			return nil, err
		}
	}

	if color == ColorColorless {
		colors := []ColorMask{ColorWhite, ColorBlue, ColorBlack, ColorRed, ColorGreen}
		color = colors[rand.Intn(len(colors))]
	}
	deckGen := DeckBuilder(difficulty, color, time.Now().UnixNano())
	deck, extraCards := deckGen.CreateStartingResources()

	cardCollection := NewCardCollection()
	for card, count := range deck {
		cardCollection.AddCard(card, count, 0)
	}
	for _, card := range extraCards {
		cardCollection.AddCard(card, 1, -1)
	}

	var gold, food, minDeckSize int
	switch difficulty {
	case DifficultyEasy:
		gold = 250
		food = 50
		minDeckSize = 36
	case DifficultyMedium:
		gold = 200
		food = 50
		minDeckSize = 39
	case DifficultyHard:
		gold = 150
		food = 50
		minDeckSize = 44
	case DifficultyExpert:
		gold = 100
		food = 50
		minDeckSize = 45
	}

	amulets := make(map[ColorMask]int)
	amulets[color] = 1
	allColors := []ColorMask{ColorWhite, ColorBlue, ColorBlack, ColorRed, ColorGreen}
	bonusAmulets := 3 - int(difficulty)
	for range bonusAmulets {
		randomColor := allColors[rand.Intn(len(allColors))]
		amulets[randomColor]++
	}

	c := Character{
		Visage:         visage,
		WalkingSprite:  sprite,
		ShadowSprite:   shadow,
		Life:           10,
		CardCollection: cardCollection,
	}

	characterInstance := NewCharacterInstance()
	characterInstance.MoveSpeed = MovementSpeed(100)

	return &Player{
		Character:         c,
		CharacterInstance: characterInstance,
		Name:              string(name),
		Gold:              gold,
		Food:              food,
		MinDeckSize:       minDeckSize,
		IsMale:            isM,
		Amulets:           amulets,
		WorldMagics:       make([]*WorldMagic, 0),
		ActiveDeck:        0,
	}, nil
}

// LoadImages reloads the player's sprite images. Required after deserializing
// from a save file since ebiten.Image doesn't survive JSON round-trips.
func (p *Player) LoadImages() error {
	spriteFn := "Ego_F.spr.png"
	shadowFn := "Sego_F.spr.png"
	if p.IsMale {
		spriteFn = "Ego_M.spr.png"
		shadowFn = "Sego_M.spr.png"
	}
	sprite, err := imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile(spriteFn))
	if err != nil {
		return fmt.Errorf("failed to load player sprite: %w", err)
	}
	shadow, err := imageutil.LoadSpriteSheet(5, 8, getEmbeddedFile(shadowFn))
	if err != nil {
		return fmt.Errorf("failed to load player shadow: %w", err)
	}
	p.WalkingSprite = sprite
	p.ShadowSprite = shadow
	return nil
}

func (p *Player) Draw(screen *ebiten.Image, options *ebiten.DrawImageOptions, screenX, screenY int) {
	screen.DrawImage(p.ShadowSprite[p.Direction][p.Frame], options)
	screen.DrawImage(p.WalkingSprite[p.Direction][p.Frame], options)

	if DebugDrawHitbox {
		p.Hitbox.Draw(screen, screenX, screenY)
	}
}

func (p *Player) NumCards() int {
	return p.CardCollection.NumCards()
}

func (p *Player) Update(viewportW, viewportH, levelW, levelH int, isBlocked func(image.Point) bool) (int, error) {
	oldX, oldY := p.X, p.Y
	dirBits := p.Move(viewportW, viewportH)
	p.updateSpeedPenalty()
	p.UpdateWithCollision(dirBits, isBlocked)

	if p.X != oldX || p.Y != oldY {
		// Player moved
		dist := math.Sqrt(math.Pow(float64(p.X-oldX), 2) + math.Pow(float64(p.Y-oldY), 2))
		p.TimeAccumulator += dist
		for p.TimeAccumulator >= TravelDistancePerDay {
			p.TimeAccumulator -= TravelDistancePerDay
			p.Days++
			for _, q := range p.ActiveQuests {
				q.DaysRemaining--
			}
			p.ExpireQuests()
		}

		p.FoodAccumulator += dist
		for p.FoodAccumulator >= TravelDistancePerFood && p.Food > 0 {
			p.FoodAccumulator -= TravelDistancePerFood
			p.Food--
		}
	}

	if p.X < viewportW/2 {
		p.X = viewportW / 2
	}
	if p.X > levelW-viewportW/2 {
		p.X = levelW - viewportW/2
	}
	if p.Y < viewportH/2 {
		p.Y = viewportH / 2
	} else if p.Y > levelH-viewportH/2 {
		p.Y = levelH - viewportH/2
	}

	return dirBits, nil
}

func (p *Player) updateSpeedPenalty() {
	p.MoveSpeedPenalty = 0.0
	if p.isStarving() {
		p.MoveSpeedPenalty = StarvationSpeedPenalty
	}
}

func (p *Player) isStarving() bool {
	return p.Food == 0
}

func (p *Player) SetLoc(loc image.Point) {
	p.X = loc.X
	p.Y = loc.Y
}

func (p *Player) Move(screenW, screenH int) (dirBits int) {
	dirBits = moveDirectionBits(ebiten.IsKeyPressed)

	if ui.Pressed() {
		dirBits |= pointerMoveDirection(ui.Position(), screenW, screenH)
	}

	return dirBits
}

func moveDirectionBits(isKeyPressed func(ebiten.Key) bool) int {
	var dirBits int
	if isKeyPressed(ebiten.KeyLeft) || isKeyPressed(ebiten.KeyA) {
		dirBits |= DirLeft
	}
	if isKeyPressed(ebiten.KeyRight) || isKeyPressed(ebiten.KeyD) {
		dirBits |= DirRight
	}
	if isKeyPressed(ebiten.KeyDown) || isKeyPressed(ebiten.KeyS) {
		dirBits |= DirDown
	}
	if isKeyPressed(ebiten.KeyUp) || isKeyPressed(ebiten.KeyW) {
		dirBits |= DirUp
	}
	return dirBits
}

func pointerMoveDirection(position image.Point, screenW, screenH int) int {
	delta := position.Sub(image.Pt(screenW/2, screenH/2))
	const moveThreshold = 50
	direction := 0
	if delta.X > moveThreshold {
		direction |= DirRight
	}
	if delta.X < -moveThreshold {
		direction |= DirLeft
	}
	if delta.Y > moveThreshold {
		direction |= DirDown
	}
	if delta.Y < -moveThreshold {
		direction |= DirUp
	}
	return direction
}

// Pixel X,Y location of player (not tile)
func (p *Player) Loc() image.Point {
	return image.Point{X: p.X, Y: p.Y}
}

const (
	MaxPlayerDecks = 3
)

// GetActiveDeck returns the player's currently active deck.
func (p *Player) GetActiveDeck() Deck {
	return p.CardCollection.GetDeck(p.ActiveDeck)
}

// SetActiveDeck sets the active deck index, clamped to [0, MaxPlayerDecks-1].
func (p *Player) SetActiveDeck(index int) {
	if index < 0 {
		index = 0
	} else if index >= MaxPlayerDecks {
		index = MaxPlayerDecks - 1
	}
	p.ActiveDeck = index
}

func (p *Player) GetDuelDeck() Deck {
	deck := p.CardCollection.GetDeck(p.ActiveDeck)

	deckSize := 0
	for _, count := range deck {
		deckSize += count
	}

	if deckSize >= p.MinDeckSize {
		return deck
	}

	landsToAdd := p.MinDeckSize - deckSize
	lands := []*Card{}
	for l := range maps.Keys(basicLands) {
		lands = append(lands, FindCardByName(l))
	}
	for range landsToAdd {
		i := rand.Intn(len(lands))
		deck[lands[i]] += 1
	}

	return deck
}

// DeckShortfall returns how many cards the active deck is below the player's
// minimum deck size, or zero when the deck is large enough. GetDuelDeck pads the
// gap with random basic lands at duel time; the deck editor warns about it first.
func (p *Player) DeckShortfall() int {
	deck := p.CardCollection.GetDeck(p.ActiveDeck)

	deckSize := 0
	for _, count := range deck {
		deckSize += count
	}

	if deckSize >= p.MinDeckSize {
		return 0
	}
	return p.MinDeckSize - deckSize
}

func (p *Player) RemoveCard(c *Card) error {
	return p.CardCollection.RemoveCard(c, 1, -1)
}

// ExitDungeon leaves the current dungeon, restoring the player's overworld life
// from the dungeon life pool and clearing the dungeon state. No-op when the
// player is not in a dungeon.
func (p *Player) ExitDungeon() {
	if p.DungeonState == nil {
		return
	}
	p.Life = p.DungeonState.DungeonLife
	p.DungeonState = nil
}

func (p *Player) AddAmulet(amulet Amulet) {
	if p.Amulets == nil {
		p.Amulets = make(map[ColorMask]int)
	}
	p.Amulets[amulet.Color]++
}

// CanAcceptQuest reports whether the player has a free quest slot.
func (p *Player) CanAcceptQuest() bool {
	return len(p.ActiveQuests) < MaxActiveQuests
}

// AddQuest accepts a quest if there is a free slot.
func (p *Player) AddQuest(q *Quest) bool {
	if !p.CanAcceptQuest() {
		return false
	}
	p.ActiveQuests = append(p.ActiveQuests, q)
	return true
}

// HasQuest reports whether the player already holds a quest with the given
// template id (so the Wiseman avoids offering duplicates).
func (p *Player) HasQuest(id string) bool {
	for _, q := range p.ActiveQuests {
		if q.ID == id {
			return true
		}
	}
	return false
}

// RemoveQuest removes the given quest from the active quests.
func (p *Player) RemoveQuest(quest *Quest) {
	kept := p.ActiveQuests[:0]
	for _, q := range p.ActiveQuests {
		if q != quest {
			kept = append(kept, q)
		}
	}
	p.ActiveQuests = kept
}

// RedeemFulfilledQuests grants the reward for every fulfilled quest, removes
// them, and returns what was paid out. Called on entering any town — walking in
// is enough to claim a completed quest. Arriving at a delivery quest's target
// city fulfills it here, so it pays out in the same visit.
func (p *Player) RedeemFulfilledQuests(city *City) []DeckQuestReward {
	return p.RedeemFulfilledQuestsWithDungeons(city, nil, image.Point{})
}

// RedeemFulfilledQuestsWithDungeons grants every fulfilled quest reward, including
// dungeon clue rewards drawn from dungeons near playerTile.
func (p *Player) RedeemFulfilledQuestsWithDungeons(city *City, dungeons []*Dungeon, playerTile image.Point) []DeckQuestReward {
	var rewards []DeckQuestReward
	kept := p.ActiveQuests[:0]
	for _, q := range p.ActiveQuests {
		if q.Type == QuestTypeDelivery && city != nil &&
			q.TargetCity != nil && q.TargetCity.Name == city.Name {
			q.IsCompleted = true
		}
		if q.IsFulfilled() {
			cards := GrantQuestReward(p, q.Reward)
			reward := q.Reward
			var clues []RevealedDungeonClue
			if reward.DungeonClues > 0 {
				var fallbackGold int
				clues, fallbackGold = GrantQuestDungeonClues(p, dungeons, playerTile, reward.DungeonClues)
				reward.Gold += fallbackGold
			}
			rewards = append(rewards, DeckQuestReward{Quest: q, Reward: reward, Cards: cards, Clues: clues})
			continue
		}
		kept = append(kept, q)
	}
	p.ActiveQuests = kept
	return rewards
}

// ExpireQuests drops any quest whose deadline has passed without being
// fulfilled and returns the number removed. A fulfilled-but-unredeemed quest
// survives so it can still be claimed at the next town.
func (p *Player) ExpireQuests() int {
	kept := p.ActiveQuests[:0]
	removed := 0
	for _, q := range p.ActiveQuests {
		if q.DaysRemaining <= 0 && !q.IsFulfilled() {
			removed++
			continue
		}
		kept = append(kept, q)
	}
	p.ActiveQuests = kept
	return removed
}

func (p *Player) HasAmulet(color ColorMask) bool {
	return p.Amulets[color] > 0
}

func (p *Player) GetAmuletCount() map[ColorMask]int {
	return p.Amulets
}

func (p *Player) GetAmulets() []Amulet {
	amulets := make([]Amulet, 0)
	for color, count := range p.Amulets {
		for range count {
			amulets = append(amulets, NewAmulet(color))
		}
	}
	return amulets
}

func (p *Player) RemoveAmulet(color ColorMask) error {
	if p.Amulets[color] < 1 {
		return fmt.Errorf("no amulet of color %s to remove", ColorMaskToString(color))
	}
	p.Amulets[color]--
	if p.Amulets[color] == 0 {
		delete(p.Amulets, color)
	}
	return nil
}

func (p *Player) HasWorldMagic(magic *WorldMagic) bool {
	return slices.Contains(p.WorldMagics, magic)
}

func (p *Player) AddWorldMagic(magic *WorldMagic) {
	if !p.HasWorldMagic(magic) {
		p.WorldMagics = append(p.WorldMagics, magic)
	}
}

func (p *Player) GetWorldMagics() []*WorldMagic {
	return p.WorldMagics
}
