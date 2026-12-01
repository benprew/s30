package screens

import (
	"fmt"
	"image/color"

	"github.com/benprew/s30/assets"
	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

type BuyCardsScreen struct {
	Buttons          []*elements.Button
	PurchaseButtons  []*elements.Button
	City             *domain.City
	Player           *domain.Player
	BgImage          *ebiten.Image
	ScreenTitle      *ebiten.Image
	CardFrame        *ebiten.Image
	PreviewIdx       int    // -1 if not previewing, else index into CardsForSale
	ErrorMsg         string // error message to display (e.g. not enough money)
	cardPlaceholders map[int]bool
	W, H             int // Screen Width/Height used for making card buttons
}

func (s *BuyCardsScreen) IsFramed() bool {
	return true
}

func (s *BuyCardsScreen) IsOverlay() bool { return false }

const (
	ResetCardsCost = 30
)

func NewBuyCardsScreen(city *domain.City, player *domain.Player, W, H int) *BuyCardsScreen {
	bgImg, err := imageutil.LoadAssetImage(assets.PathBuyCards)
	if err != nil {
		panic(fmt.Sprintf("Unable to load BuyCards.png: %s", err))
	}

	if len(city.CardsForSale) == 0 {
		city.CardsForSale = domain.MkCards()
	}

	sprite, err := imageutil.LoadAssetButtonMap(assets.PathBuyCardsSprite, assets.PathBuyCardsSpriteMap)
	if err != nil {
		panic(fmt.Sprintf("Unable to load BuyCards button map: %s", err))
	}
	title := imageutil.ScaleImage(ebiten.NewImageFromImage(sprite[4]), SCALE)

	frames, err := imageutil.LoadAssetSpriteSheet(6, 2, assets.PathBuyButtons)
	if err != nil {
		panic(fmt.Sprintf("Unable to load Buybuttons.spr.png: %s", err))
	}
	frameImg := frames[0][0]
	screen := &BuyCardsScreen{
		City:        city,
		Player:      player,
		BgImage:     bgImg,
		ScreenTitle: title,
		CardFrame:   frameImg,
		PreviewIdx:  -1,
		ErrorMsg:    "",
		W:           W,
		H:           H,
	}
	screen.Buttons, screen.cardPlaceholders = screen.mkCardButtons()
	screen.PurchaseButtons = mkPurchaseButtons()
	return screen
}

func (s *BuyCardsScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {
	cityOpts := &ebiten.DrawImageOptions{}
	cityOpts.GeoM.Scale(SCALE, SCALE)
	cityOpts.GeoM.Translate(100.0, 75.0) // Offset the image
	screen.DrawImage(s.BgImage, cityOpts)

	titleOpts := &ebiten.DrawImageOptions{}
	titleWidth := float64(s.ScreenTitle.Bounds().Dx())
	titleHeight := float64(s.ScreenTitle.Bounds().Dy())
	titleX := (float64(W) - titleWidth) / 2.0
	titleY := 100.0
	titleOpts.GeoM.Translate(titleX, titleY)
	screen.DrawImage(s.ScreenTitle, titleOpts)

	titleText := elements.NewText(30, "Cards for Sale", int(titleX), int(titleY))
	titleText.HAlign = elements.AlignCenter
	titleText.VAlign = elements.AlignMiddle
	titleText.BoundsW = titleWidth
	titleText.BoundsH = titleHeight
	titleText.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)

	frameOpts := &ebiten.DrawImageOptions{}
	frameOpts.GeoM.Scale(scale, scale)
	for _, b := range s.Buttons {
		b.Draw(screen, frameOpts, scale)
	}

	if s.PreviewIdx < 0 && s.ErrorMsg != "" {
		errText := elements.NewText(24, s.ErrorMsg, 0, 490)
		errText.BoundsW = float64(W)
		errText.HAlign = elements.AlignCenter
		errText.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}

	// Draw card preview if active
	if s.PreviewIdx >= 0 && s.PreviewIdx < len(s.City.CardsForSale) {
		card := s.City.CardsForSale[s.PreviewIdx]
		if card == nil {
			return
		}
		cardImg, err := card.CardImage(domain.CardViewFull)
		if err != nil {
			return
		}
		fw, fh := s.CardFrame.Bounds().Dx(), s.CardFrame.Bounds().Dy()
		cw := cardImg.Bounds().Dx()
		centerX := (W - fw) / 2
		centerY := (H - fh) / 2
		frameOpts := &ebiten.DrawImageOptions{}
		frameOpts.GeoM.Translate(float64(centerX), float64(centerY))
		screen.DrawImage(s.CardFrame, frameOpts)
		// Draw card image inside frame (centered)
		cardOpts := &ebiten.DrawImageOptions{}
		cardOpts.GeoM.Translate(float64(centerX+(fw-cw)/2), float64(80))
		screen.DrawImage(cardImg, cardOpts)
		// Draw prompt using Text element
		s.layoutPurchaseButtons(W, H)
		prompt := "Buy this card?"
		promptX := int(centerX + (fw / 2) - (len(prompt) * 8))
		promptY := int(centerY + fh - 110)
		promptText := elements.NewText(32, prompt, promptX, promptY)
		promptText.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		for _, b := range s.PurchaseButtons {
			b.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		}
		// Draw error message if present using Text element
		if s.ErrorMsg != "" {
			errX := int(centerX + (fw / 2) - (len(s.ErrorMsg) * 7))
			errY := int(centerY + fh - 10)
			errText := elements.NewText(24, s.ErrorMsg, errX, errY)
			errText.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
		}
	}
}

func (s *BuyCardsScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	s.updateCardArt()

	options := &ebiten.DrawImageOptions{}

	// If previewing, handle keyboard and touch confirmation.
	if s.PreviewIdx >= 0 {
		if inpututil.IsKeyJustPressed(ebiten.KeyY) && s.Player != nil && s.PreviewIdx < len(s.City.CardsForSale) {
			s.buyCard()
			return screenui.BuyCardsScr, nil, nil
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyN) || inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
			s.dismissPreview()
			return screenui.BuyCardsScr, nil, nil
		}
		s.layoutPurchaseButtons(W, H)
		for _, b := range s.PurchaseButtons {
			b.Update(options, 1.0, W, H)
			if !b.IsClicked() {
				continue
			}
			switch b.ID {
			case "buy_yes":
				if s.Player != nil && s.PreviewIdx < len(s.City.CardsForSale) {
					s.buyCard()
				}
			case "buy_no":
				s.dismissPreview()
			}
			return screenui.BuyCardsScr, nil, nil
		}
		return screenui.BuyCardsScr, nil, nil
	}

	for i := range s.Buttons {
		b := s.Buttons[i]
		b.Update(options, scale, W, H)
		if b.ID == "done" && b.IsClicked() {
			return screenui.CityScr, nil, nil
		}
		if b.ID == "new_cards" && b.IsClicked() {
			s.resetCards()
			return screenui.BuyCardsScr, nil, nil
		}
		// Detect card or price click
		if b.IsClicked() {
			if len(b.ID) > 5 && b.ID[:5] == "card_" {
				idx := -1
				fmt.Sscanf(b.ID, "card_%d", &idx)
				s.PreviewIdx = idx
				s.ErrorMsg = ""
				return screenui.BuyCardsScr, nil, nil
			}
			if len(b.ID) > 6 && b.ID[:6] == "price_" {
				idx := -1
				fmt.Sscanf(b.ID, "price_%d", &idx)
				s.PreviewIdx = idx
				s.ErrorMsg = ""
				return screenui.BuyCardsScr, nil, nil
			}
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		return screenui.CityScr, nil, nil
	}
	return screenui.BuyCardsScr, nil, nil
}

func (s *BuyCardsScreen) updateCardArt() {
	if len(s.cardPlaceholders) == 0 {
		return
	}
	for i, card := range s.City.CardsForSale {
		if s.cardPlaceholders[i] && card.ImageLoaded() {
			cardUpperImg, err := card.CardImage(domain.CardViewArtMini)
			if err != nil || cardUpperImg == nil {
				continue
			}
			cardBtnID := fmt.Sprintf("card_%d", i)
			for _, b := range s.Buttons {
				if b.ID == cardBtnID {
					b.SetImage(cardUpperImg, 1)
					delete(s.cardPlaceholders, i)
					break
				}
			}
		}
	}
}

func (s *BuyCardsScreen) dismissPreview() {
	s.ErrorMsg = ""
	s.PreviewIdx = -1
}

func (s *BuyCardsScreen) layoutPurchaseButtons(W, H int) {
	if len(s.PurchaseButtons) != 2 || s.CardFrame == nil {
		return
	}
	fw, fh := s.CardFrame.Bounds().Dx(), s.CardFrame.Bounds().Dy()
	startX := (W - fw) / 2
	buttonY := (H-fh)/2 + fh - 78
	gap := 16
	totalW := s.PurchaseButtons[0].Bounds.Dx() + gap + s.PurchaseButtons[1].Bounds.Dx()
	buttonX := startX + (fw-totalW)/2
	s.PurchaseButtons[0].MoveTo(buttonX, buttonY)
	s.PurchaseButtons[1].MoveTo(buttonX+s.PurchaseButtons[0].Bounds.Dx()+gap, buttonY)
}

func (s *BuyCardsScreen) buyCard() {
	s.ErrorMsg = ""
	card := s.City.CardsForSale[s.PreviewIdx]
	price := card.Card().Price
	if s.Player.Gold >= price {
		fmt.Println("Buying card:", s.PreviewIdx, "name:", card.Name(), "for", price, "gold")
		s.Player.Gold -= price
		s.Player.CardCollection.AddPrinting(card, 1)
		if am := gameaudio.Get(); am != nil {
			am.PlaySFX(gameaudio.SFXTreasure)
		}
		s.City.CardsForSale = append(s.City.CardsForSale[:s.PreviewIdx], s.City.CardsForSale[s.PreviewIdx+1:]...)
		s.Buttons, s.cardPlaceholders = s.mkCardButtons()
		s.PreviewIdx = -1
	} else {
		s.ErrorMsg = "Not enough money!"
	}
}

func (s *BuyCardsScreen) resetCards() {
	s.ErrorMsg = ""
	if s.Player != nil && s.Player.Gold >= ResetCardsCost {
		s.Player.Gold -= ResetCardsCost
		if am := gameaudio.Get(); am != nil {
			am.PlaySFX(gameaudio.SFXTreasure)
		}
		s.City.CardsForSale = domain.MkCards()
		s.Buttons, s.cardPlaceholders = s.mkCardButtons()
		s.PreviewIdx = -1
	} else {
		s.ErrorMsg = "Not enough money!"
	}
}

func (s *BuyCardsScreen) mkCardButtons() ([]*elements.Button, map[int]bool) {
	sprite, err := imageutil.LoadAssetButtonMap(assets.PathBuyCardsSprite, assets.PathBuyCardsSpriteMap)
	if err != nil {
		panic(fmt.Sprintf("Unable to load BuyCards button map: %s", err))
	}
	btnFontFace := &text.GoTextFace{
		Source: fonts.MtgFont,
		Size:   24,
	}

	placeholders := make(map[int]bool)
	cards := make([]*elements.Button, 0)
	for i, card := range s.City.CardsForSale {
		if !card.ImageLoaded() {
			placeholders[i] = true
		}

		cardUpperImg, err := card.CardImage(domain.CardViewArtMini)
		if err != nil {
			fmt.Printf("WARN: Unable to load card image for %s: %v\n", card.Name(), err)
			continue
		}

		priceLabel := ebiten.NewImageFromImage(sprite[4])
		priceText := fmt.Sprintf("%d", card.Card().Price)
		priceFontFace := &text.GoTextFace{
			Source: fonts.MtgFont,
			Size:   16,
		}
		textX, textY := elements.AlignText(priceLabel, priceText, priceFontFace, elements.AlignCenter, elements.AlignMiddle)
		priceOptions := &ebiten.DrawImageOptions{}
		priceOptions.GeoM.Translate(textX, textY)
		text.Draw(priceLabel, priceText, priceFontFace, &text.DrawOptions{DrawImageOptions: *priceOptions})

		x := 120 + (i * 160)
		cardBtn := elements.NewButton(cardUpperImg, cardUpperImg, cardUpperImg, x, 200, 1)
		cardBtn.ID = fmt.Sprintf("card_%d", i)
		cards = append(cards, cardBtn)

		priceBtn := elements.NewButton(priceLabel, priceLabel, priceLabel, x, 320, 1.0)
		priceBtn.ID = fmt.Sprintf("price_%d", i)
		cards = append(cards, priceBtn)
	}

	rerollText := fmt.Sprintf("Reroll Cards (%dg)", ResetCardsCost)
	rerollW, _ := elements.TextButtonSize(rerollText, btnFontFace)
	spriteW := float64(sprite[0].Bounds().Dx())
	doneW := int(spriteW * SCALE)
	gap := 30
	startX := (s.W - rerollW - gap - doneW) / 2
	rerollScaleX := float64(rerollW) / spriteW

	rerollBtn := elements.NewButton(
		imageutil.ScaleImageInd(sprite[0], rerollScaleX, SCALE),
		imageutil.ScaleImageInd(sprite[1], rerollScaleX, SCALE),
		imageutil.ScaleImageInd(sprite[2], rerollScaleX, SCALE),
		startX, 420, 1,
	)
	rerollBtn.ButtonText = elements.ButtonText{
		Text:      rerollText,
		Font:      btnFontFace,
		TextColor: color.White,
		HAlign:    elements.AlignCenter,
		VAlign:    elements.AlignMiddle,
	}
	rerollBtn.ID = "new_cards"

	doneBtn := elements.NewButton(sprite[0], sprite[1], sprite[2], rerollBtn.Bounds.Max.X+gap, 420, SCALE)
	doneBtn.ButtonText = elements.ButtonText{
		Text:      "Done",
		Font:      btnFontFace,
		TextColor: color.White,
		HAlign:    elements.AlignCenter,
		VAlign:    elements.AlignMiddle,
	}
	doneBtn.ID = "done"

	buttons := []*elements.Button{rerollBtn, doneBtn}
	buttons = append(buttons, cards...)

	return buttons, placeholders
}

func mkPurchaseButtons() []*elements.Button {
	btnSprites, err := imageutil.LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		panic(fmt.Sprintf("Unable to load purchase buttons: %s", err))
	}
	fontFace := &text.GoTextFace{Source: fonts.MtgFont, Size: 20}
	return []*elements.Button{
		elements.NewButtonFromConfig(elements.ButtonConfig{
			Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
			Text: "Yes", Font: fontFace, ID: "buy_yes", Important: true,
		}),
		elements.NewButtonFromConfig(elements.ButtonConfig{
			Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
			Text: "No", Font: fontFace, ID: "buy_no", Important: true,
		}),
	}
}
