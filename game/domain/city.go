package domain

import (
	"encoding/json"
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
)

type BoonType int

const (
	BoonNone BoonType = iota
	BoonQuest
	BoonBonusLife
	BoonEnemyDeckInfo
	BoonWorldMagicLocation
	BoonBonusCard
	BoonDungeonClue
)

func (b BoonType) IsQuest() bool {
	return b == BoonQuest
}

type CityTier int

const (
	TierHamlet  CityTier = 1
	TierTown    CityTier = 2
	TierCapital CityTier = 3
)

const (
	cityTierHamlet  = "Hamlet"
	cityTierTown    = "Town"
	cityTierCapital = "Capital"
	cityTierUnknown = "Unknown"
)

func (ct CityTier) String() string {
	switch ct {
	case TierHamlet:
		return cityTierHamlet
	case TierTown:
		return cityTierTown
	case TierCapital:
		return cityTierCapital
	default:
		return cityTierUnknown
	}
}

// represents the cities and villages on the map
type City struct {
	Tier               CityTier
	Name               string
	X                  int
	Y                  int
	Population         int
	BackgroundImage    *ebiten.Image
	CardsForSale       ShopStock
	AmuletColor        ColorMask
	AssignedWorldMagic *WorldMagic
	IsManaLinked       bool
	WisemanBoon        BoonType
	BoonGranted        bool
	ProposedQuest      *Quest
	QuestAvailableDay  int
}

// CanOfferQuest reports whether the player can take a new quest from this city.
func (c *City) CanOfferQuest(player *Player) bool {
	if !player.CanAcceptQuest() || player.Days < c.QuestAvailableDay {
		return false
	}
	for _, q := range player.ActiveQuests {
		if q.OriginCity != "" && q.OriginCity == c.Name {
			return false
		}
	}
	return true
}

// ==============================================================================
// 1.14 Why do the prices change for cards?
// ==============================================================================
//
//   It seems that each town or village has a different rate for cards.
//   There are 6 different types of cards: the 5 colors and colorless. Each
//   card has a fixed rate, for example, basic lands are 20 gold. The
//   easiest way to find out the rate at which a color is going for is to
//   attempt to sell a basic land when you are editing you deck at that
//   town/village. Here is a short table which I think works.
//
//     Rate	   Land Price Colorless Land
//     ----    ---------- --------------
//     50%     10         50
//     75%     15         75
//     100%    20         100
//     150%    25         125
//     200%    30         150
//
//   Usually Towns have a higher rate than villages. It also seems that the
//   buying price is exactly the same as the selling price.
//   I don't know if table is correct. It seems like the colorless land
//   prices are not right at all. Also, the card prices are rounded to the
//   nearest 5 gold.
//
//   Note: You can combine this knowledge with the Negative Card Bug. Go to
//   a village where the rate for that card is 50% and sell -50 of that
//   card. Then go to a town where the rate is 200% and sell those cards.
//   Instant Free Cash!
//
//   Note: Beth Moursund says that there should be a difference between the
//   buying price and the selling price, but I've never seen a difference.

func (c *City) FoodCost() int {
	return int(c.Tier) * 10
}

func (c *City) HasWorldMagic() bool {
	return c.AssignedWorldMagic != nil
}

func (c *City) GetWorldMagic() *WorldMagic {
	return c.AssignedWorldMagic
}

type ShopStock []*OwnedCard

func (stock *ShopStock) UnmarshalJSON(data []byte) error {
	var saved []*savedPrinting
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	if saved == nil {
		*stock = nil
		return nil
	}
	cards := make(ShopStock, len(saved))
	for i, reference := range saved {
		if reference != nil {
			cards[i] = reference.resolve(nil)
		}
	}
	*stock = cards
	return nil
}

func MkCards() ShopStock {
	eligible := make([]*Card, 0, len(CARDS))
	for _, card := range CARDS {
		if card.CanAppearInShop() {
			eligible = append(eligible, card)
		}
	}
	if len(eligible) == 0 {
		return nil
	}
	cards := make(ShopStock, 0, 5)
	for range 5 {
		card := eligible[rand.Intn(len(eligible))]
		cards = append(cards, card.RandomPrinting())
	}
	return cards
}
