package screens

import (
	"fmt"
	"image"
	"image/color"

	"github.com/benprew/s30/assets"
	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// QuestRewardScreen is an overlay shown when the player walks into a town with
// one or more completed deck-changing quests. It displays the gold and cards
// won over the Winbk_Questn quest-rewards background, then enters the town.

const (
	qrLogicalW     = 1024
	qrLogicalH     = 768
	qrPanelW       = 760
	qrCardsPerPage = 3
	qrCardGap      = 12
	qrLineHeight   = 30
)

type qrReward struct {
	title string
	gold  int
	cards []*domain.OwnedCard
	clues []domain.RevealedDungeonClue
}

func (r qrReward) cardImage(index int) (*ebiten.Image, error) {
	return r.cards[index].CardImage(domain.CardViewFullMini)
}

type QuestRewardScreen struct {
	rewards []qrReward
	page    int
	bg      *ebiten.Image
	dim     *ebiten.Image
	panelX  int
	panelY  int
	panelH  int

	city   *domain.City
	player *domain.Player
	level  *world.Level
}

func (s *QuestRewardScreen) IsFramed() bool { return false }

func (s *QuestRewardScreen) IsOverlay() bool { return false }

func NewQuestRewardScreen(rewards []domain.DeckQuestReward, city *domain.City, player *domain.Player, level *world.Level) *QuestRewardScreen {
	bg := loadQuestRewardBg()
	panelW, panelH := qrPanelW, qrPanelW/2
	if bg != nil {
		b := bg.Bounds()
		scale := float64(qrPanelW) / float64(b.Dx())
		bg = imageutil.ScaleImage(bg, scale)
		panelW = bg.Bounds().Dx()
		panelH = bg.Bounds().Dy()
	}

	if panelH < 500 {
		panelH = 500
		if bg != nil {
			bg = imageutil.ScaleImageInd(bg, 1, float64(panelH)/float64(bg.Bounds().Dy()))
		}
	}

	dim := ebiten.NewImage(qrLogicalW, qrLogicalH)
	dim.Fill(color.RGBA{0, 0, 0, 160})

	qr := make([]qrReward, 0, len(rewards))
	for _, r := range rewards {
		cards := make([]*domain.OwnedCard, 0, len(r.Cards))
		for _, c := range r.Cards {
			if c == nil || c.Card() == nil {
				continue
			}
			cards = append(cards, c)
		}
		if len(cards) == 0 {
			qr = append(qr, qrReward{title: r.Quest.Title, gold: r.Reward.Gold, clues: r.Clues})
		}
		for start := 0; start < len(cards); start += qrCardsPerPage {
			gold := 0
			var clues []domain.RevealedDungeonClue
			if start == 0 {
				gold = r.Reward.Gold
				clues = r.Clues
			}
			end := min(start+qrCardsPerPage, len(cards))
			qr = append(qr, qrReward{
				title: r.Quest.Title, gold: gold,
				cards: cards[start:end],
				clues: clues,
			})
		}
	}

	return &QuestRewardScreen{
		rewards: qr,
		bg:      bg,
		dim:     dim,
		panelX:  (qrLogicalW - panelW) / 2,
		panelY:  (qrLogicalH - panelH) / 2,
		panelH:  panelH,
		city:    city,
		player:  player,
		level:   level,
	}
}

func loadQuestRewardBg() *ebiten.Image {
	img, err := imageutil.LoadAssetImage(assets.DirDuel + "/Winbk_Questn.pic.png")
	if err != nil {
		return nil
	}
	return img
}

func (s *QuestRewardScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {
	dimOpts := &ebiten.DrawImageOptions{}
	dimOpts.GeoM.Scale(scale, scale)
	screen.DrawImage(s.dim, dimOpts)

	if s.bg != nil {
		bgOpts := &ebiten.DrawImageOptions{}
		bgOpts.GeoM.Scale(scale, scale)
		bgOpts.GeoM.Translate(float64(s.panelX)*scale, float64(s.panelY)*scale)
		screen.DrawImage(s.bg, bgOpts)
	}

	title := elements.NewText(36, "Quest Complete!", s.panelX, s.panelY+24)
	title.Color = color.RGBA{255, 230, 150, 255}
	title.HAlign = elements.AlignCenter
	title.BoundsW = qrPanelW
	title.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	y := s.panelY + 90
	for _, r := range s.rewards[s.page:min(s.page+1, len(s.rewards))] {
		header := r.title
		if r.gold > 0 {
			header = fmt.Sprintf("%s   +%d gold", r.title, r.gold)
		}
		line := elements.NewText(24, header, s.panelX+60, y)
		line.Color = color.White
		line.Draw(screen, &ebiten.DrawImageOptions{}, scale)
		y += qrLineHeight

		if len(r.cards) > 0 {
			cardX := s.panelX + 60
			for i := range r.cards {
				img, err := r.cardImage(i)
				if err != nil {
					continue
				}
				opts := &ebiten.DrawImageOptions{}
				opts.GeoM.Scale(scale, scale)
				opts.GeoM.Translate(float64(cardX)*scale, float64(y)*scale)
				screen.DrawImage(img, opts)
				cardX += img.Bounds().Dx() + qrCardGap
			}
			y += domain.CardFullMiniHeight + 12
		}
		for _, c := range r.clues {
			if c.Dungeon == nil {
				continue
			}
			clueHeader := elements.NewText(22, fmt.Sprintf("Dungeon Clue: %s", c.Dungeon.Name), s.panelX+60, y)
			clueHeader.Color = color.RGBA{255, 225, 130, 255}
			clueHeader.Draw(screen, &ebiten.DrawImageOptions{}, scale)
			y += qrLineHeight
			clueLine := elements.NewText(20, "  "+c.Clue.Text, s.panelX+60, y)
			clueLine.Color = color.RGBA{230, 230, 245, 255}
			clueLine.Draw(screen, &ebiten.DrawImageOptions{}, scale)
			y += qrLineHeight
		}
		y += 8
	}

	promptText := "Click to continue"
	if s.page+1 < len(s.rewards) {
		promptText = fmt.Sprintf("Click for next reward (%d/%d)", s.page+1, len(s.rewards))
	}
	prompt := elements.NewText(20, promptText, s.panelX, s.panelY+s.panelH-40)
	prompt.Color = color.RGBA{220, 220, 220, 255}
	prompt.HAlign = elements.AlignCenter
	prompt.BoundsW = qrPanelW
	prompt.Draw(screen, &ebiten.DrawImageOptions{}, scale)
}

func (s *QuestRewardScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	if questRewardContinues(
		ui.Click(image.Rect(0, 0, W, H)),
		inpututil.IsKeyJustPressed(ebiten.KeySpace),
		inpututil.IsKeyJustPressed(ebiten.KeyEscape),
	) {
		if s.page+1 < len(s.rewards) {
			s.page++
			return screenui.QuestRewardScr, nil, nil
		}
		return screenui.CityScr, NewCityScreen(s.city, s.player, s.level), nil
	}
	return screenui.QuestRewardScr, nil, nil
}

func questRewardContinues(clicked, space, escape bool) bool {
	return clicked || space || escape
}

func questRewardSound(rewards []domain.DeckQuestReward) gameaudio.SFX {
	for _, reward := range rewards {
		if reward.Reward.ManaLinks > 0 {
			return gameaudio.SFXManalink
		}
	}
	return gameaudio.SFXReward
}
