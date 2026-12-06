package assets

// File path constants for base assets under assets/.
const (
	// Fonts
	PathMagicTTF    = "fonts/Planewalker-38m6.ttf"
	PathMagicSymTTF = "fonts/PlanewalkerDings-Pl9d.ttf"

	// Card data
	PathCardsPlainJSON = "card_info/scryfall_cards.json"
	PathCardsJSON      = "card_info/scryfall_cards.json.zst"
	PathTokenCardsJSON = "card_info/token_cards.json"

	// World terrain and structures
	PathLandtile         = "art/screens/world/land/Landtile.spr.png"
	PathLand             = "art/screens/world/land/Land.spr.png"
	PathSland            = "art/screens/world/land/Sland.spr.png"
	PathIcons            = "art/screens/Icons.spr.png"
	PathIconb            = "art/screens/Iconb.spr.png"
	PathLand2            = "art/screens/world/land/Land2.spr.png"
	PathSland2           = "art/screens/world/land/Sland2.spr.png"
	PathCstlineMap       = "art/screens/world/land/Cstline_map.txt"
	PathCstline2         = "art/screens/world/land/Cstline2.spr.png"
	PathCstline          = "art/screens/world/land/Cstline1.spr.png"
	PathCastles1         = "art/screens/world/land/Castles1.spr.png"
	PathCastles2         = "art/screens/world/land/Castles2.spr.png"
	PathCities1          = "art/screens/world/land/Locatn01.spr.png"
	PathDungeons         = "art/screens/world/land/Locatn03.spr.png"
	PathRandomEncounters = "art/screens/world/land/Locatn07.spr.png"
	PathWorldFrame       = "art/screens/world/Advinter1024.pic.png"
	PathWorldSpr         = "art/screens/world/Worlds.spr.png"
	PathQuestScroll      = "art/screens/world/Questnew.spr.png"
	PathRoads            = "art/screens/world/land/Roads.spr.png"

	// Dungeon interiors and clue screens
	PathDungeonBackground = "art/screens/dungeons/Cavebkgd.pic.png"
	PathDungeonBoard      = "art/screens/dungeons/Dung_Bd.pic.png"
	PathDungeonBar        = "art/ui/Dun_Bar.pic.png"
	PathDungeonClueBg     = "art/screens/dungeons/Clueback.pic.png"
	PathDungeonClueBtns   = "art/screens/dungeons/Cluebutn.pic.png"
	PathDungeon1          = "art/screens/dungeons/Dungeon1.spr.png"
	PathDungeon2          = "art/screens/dungeons/Dungeon2.spr.png"
	PathDungeon3          = "art/screens/dungeons/Dungeon3.spr.png"
	PathDungeonW          = "art/screens/dungeons/Dungeonw.spr.png"
	PathDungeonU          = "art/screens/dungeons/Dungeonu.spr.png"
	PathDungeonB          = "art/screens/dungeons/Dungeonb.spr.png"
	PathDungeonR          = "art/screens/dungeons/Dungeonr.spr.png"
	PathDungeonG          = "art/screens/dungeons/Dungeong.spr.png"

	// City screens
	PathCity              = "art/screens/city/City.png"
	PathVillage           = "art/screens/city/Village.png"
	PathBuyCards          = "art/screens/city/Buycards.png"
	PathBuyCardsSprite    = "art/screens/city/Smbuybttn.png"
	PathBuyCardsSpriteMap = "art/screens/city/Smbuybttn_map.json"
	PathWiseman           = "art/screens/city/Wiseman3.pic.png"
	PathBuyButtons        = "art/screens/Buybuttons.spr.png"
	PathAmsprite          = "art/screens/Amsprite.spr.png"

	// Minimap
	PathMiniMapTerrSpr        = "art/screens/mini_map/Ttsprite.spr.png"
	PathMiniMapFrame          = "art/screens/mini_map/Mapback.pic.png"
	PathMiniMapFrameSprite    = "art/screens/mini_map/Mapbttns.pic.png"
	PathMiniMapFrameSpriteMap = "art/screens/mini_map/Mapbttns_map.json"

	// Configs
	PathCardTiersTOML = "configs/card_tiers.toml"
	PathWorldTOML     = "configs/world.toml"

	// Duel screens
	PathStatbutt          = "art/screens/Statbutt.spr.png"
	PathDuelAnteBorder    = "art/screens/duel_ante/Prdfrmb.pic.png"
	PathDuelAnteBorderMap = "art/screens/duel_ante/Prdfrmb_map.json"
	PathDuelAnteStats     = "art/screens/duel_ante/Prdfrma.pic.png"
	PathDuelAnteStatsMap  = "art/screens/duel_ante/Prdfrma_map.json"
	PathDuelLoseBg        = "art/screens/duel_ante/Losedul2.pic.png"
	PathDuelWinBg         = "art/screens/duel_win/Winbak01.pic.png"
	PathDuelWinTextBox    = "art/screens/duel_win/Endplak.pic.png"

	// Edit deck screen
	PathEditDeckBg                 = "art/screens/edit_deck/Dekbar1.pic.png"
	PathEditDeckTile               = "art/screens/edit_deck/Dektile4.pic.png"
	PathEditDeckTerrain            = "art/screens/duel/Terr_Bluemana.pic.png"
	PathEditDeckFilterSheet        = "art/screens/edit_deck/sprite_sheet.png"
	PathEditDeckFilterSheetHover   = "art/screens/edit_deck/sprite_sheet_hover.png"
	PathEditDeckFilterSheetPressed = "art/screens/edit_deck/sprite_sheet_pressed.png"
	PathEditDeckGoldPlate          = "art/screens/edit_deck/Dektit1.pic.png"
	PathEditDeckBtn1               = "art/screens/edit_deck/Dekbtn1.pic.png"
	PathEditDeckBtn2               = "art/screens/edit_deck/Dekbtn2.pic.png"
	PathEditDeckBtn3               = "art/screens/edit_deck/Dekbtn3.pic.png"

	// Shared UI
	PathInfoBar    = "art/ui/MapBttns.png"
	PathInfoBarMap = "art/ui/MapBttns_map.json"
	PathTradbut1   = "art/ui/Tradbut1.pic.png"
	PathMenuSquare = "art/ui/MenuSquare.png"

	// Start screen
	PathStartTitle      = "art/screens/start/Title.pic.png"
	PathStartMenu2      = "art/screens/start/Menu2.pic.png"
	PathStartMenu2Norm  = "art/screens/start/Menu2-Norm.pic.png"
	PathStartMenu2Hi    = "art/screens/start/Menu2-Hi.pic.png"
	PathStartMenu3      = "art/screens/start/Menu3.pic.png"
	PathStartMenu3But1  = "art/screens/start/Menu3-But1.pic.png"
	PathStartMenu3but   = "art/screens/start/Menu3but.pic.png"

	// Card images and text
	PathCardBlank     = "art/card/Cardbk_Gold.pic.png"
	PathCardImagesZip = "art/cardimages.zip"
	PathAdvblocksTXT  = "text/Advblocks.txt"
)

// Directory path constants for asset collections under assets/.
const (
	DirCardImages    = "art/cardimages"
	DirCharacters    = "art/screens/world/characters"
	DirMiniMap       = "art/screens/mini_map"
	DirRogueVisages  = "art/rogues"
	DirRogueConfigs  = "configs/rogues"
	DirQuestConfigs  = "configs/quests"
	DirDuel          = "art/screens/duel"
	DirDuelAnte      = "art/screens/duel_ante"
	DirRandEncounter = "art/screens/rand_encounter"
	DirAudioSFX      = "audio/sfx"
	DirAudioBGM      = "audio/bgm"
)
