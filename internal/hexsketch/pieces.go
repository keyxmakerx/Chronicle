// Pieces mirror PIECES in internal/plugins/maps/static/js/map_hex_art.js;
// TestPiecesMatchArt keeps the two in step.

package hexsketch

// Pieces are the names of each land's tiles, in the order the hex layer
// numbers them (a hex's piece is an index into its land's list).
var Pieces = map[string][]string{
	"forest":   {"Mixed woods", "Pine forest", "Oak grove", "Birch wood", "Autumn wood", "Clearing", "Old growth", "Woodcutter’s camp", "Forest stream", "Fey wood", "Blighted wood", "Jungle", "Forest shrine", "Hunting lodge", "Elf village", "Forest ruins", "Fey ring"},
	"mountain": {"Peaks", "Great peak", "Ridge", "Volcano", "Snowy massif", "Red mesa", "Mountain pass", "Crags", "Mountain lake", "Mine", "Glacier", "Foothills", "Mountain monastery", "Dwarf gate", "Eagle’s eyrie", "Mountain fortress"},
	"hills":    {"Rolling hills", "Rocky hills", "Terraced farms", "Wooded hills", "Standing stones", "Barrow", "Heather moor", "Lone knoll", "Sheep pasture", "Quarry", "Watchtower", "Cliffs", "Hill fort", "Ruined keep", "Hill village", "Windmills", "Rune circle"},
	"plains":   {"Meadow", "Wildflowers", "Farmland", "Wheat", "Lone tree", "Scattered trees", "Boulders", "Pond", "Savanna", "Crossroads", "Farmstead", "Camp", "River bend", "Stone bridge", "Lakeside village", "Caravan", "Tournament field"},
	"swamp":    {"Fen", "Mangroves", "Reed bed", "Dead marsh", "Lily ponds", "Peat bog", "Cypress swamp", "Stilt hut", "Sunken ruins", "Toadstool mire", "Wisp marsh", "Island", "Witch’s hut", "Boardwalk", "Bog village", "Ferry crossing"},
	"desert":   {"Dunes", "Great dunes", "Rocky desert", "Oasis", "Mesas", "Salt flat", "Cactus field", "Canyon", "Bones", "Pyramid", "Ruins", "Nomad camp", "Dry flats", "Dry riverbed", "Road and cairn", "Mud-brick hamlet", "City gate", "Caravanserai", "Oasis town", "Fallen colossus", "Rock-cut tomb", "Salt mine", "Stone arch", "Date palm grove", "Desert watchtower", "Small village", "Beacon tower", "Wadi", "Rock outcrop", "Old well", "Palm stand"},
	"snow":     {"Snowfield", "Snowy pines", "Ice spikes", "Frozen lake", "Crevasses", "Snowy hills", "Tundra", "Frost rocks", "Snowed ruins", "Igloo camp", "Ice cave", "Hot spring", "Snowed village", "Frozen river", "Reindeer herd", "Snow fort"},
	"water":    {"Open water", "Calm lake", "Rough sea", "Shallows", "Reef", "Sea rocks", "Islet", "Kelp", "Whirlpool", "Ice floes", "Shipwreck", "Sea stacks", "Fishing boats", "Island chapel", "Merchant ship", "Lighthouse islet"},
	"town":     {"Hamlet", "Village", "Town", "Walled city", "Capital", "Castle", "Watchtower", "Temple", "Ruins", "Port", "Fort", "Wizard’s tower", "Market town", "River town", "Cathedral town", "Mining town"},
	"jungle":   {"Rainforest", "Palm jungle", "Bamboo grove", "Giant trees", "Jungle river", "Vine thicket", "Jungle clearing", "Waterfall pool", "Overgrown temple", "Tree village", "Flowering jungle", "Jungle hills", "Jungle gorge", "River village", "Ziggurat", "Rope bridge"},
	"farmland": {"Patchwork fields", "Wheat fields", "Orchard", "Vineyard", "Pasture", "Rice paddies", "Ploughed fields", "Mill", "Farm village", "Barns", "Hedgerows", "Harvest", "Manor house", "Lavender fields", "Walled garden"},
	"scrub":    {"Dry grass", "Thornbrush", "Savanna trees", "Rocky scrub", "Dry riverbed", "Waterhole", "Termite mounds", "Tall grass", "Red earth", "Herders’ camp", "Lone baobab", "Burnt scrub", "Trading post", "Kopjes", "Cattle drive"},
	"badlands": {"Broken ground", "Hoodoos", "Mesa", "Deep canyon", "Buttes", "Striped hills", "Dry gulch", "Boulder field", "Petrified forest", "Cliff dwellings", "Bone yard", "Bandit hideout", "Ghost town", "Mine entrance", "Canyon bridge"},
	"waste":    {"Ash plain", "Cracked earth", "Dead trees", "Rubble field", "Tar pits", "Battlefield", "Bone field", "Poison pools", "Fallen city", "Crater", "Cursed ground", "Scavenger camp", "Ruined tower", "Burned village", "Necropolis", "Arcane rift"},
	"volcanic": {"Lava field", "Cinder cones", "Lava river", "Lava lake", "Obsidian spires", "Ash dunes", "Steam vents", "Caldera", "Basalt columns", "Sulphur springs", "Burnt forest", "Fire temple", "Forge town", "Dragon’s lair", "Obsidian quarry", "Fire giant fort"},
	"coast":    {"Sandy beach", "Rocky shore", "Dunes", "Sea cliffs", "Tidal flats", "Cove", "Palm beach", "Lagoon", "Fishing village", "Lighthouse", "Wreck on the sand", "River mouth", "Smugglers’ cove", "Sea fort", "Harbour", "Shipyard"},
	"deep":     {"Deep water", "Swells", "Abyss", "Maelstrom", "Sea serpent", "Icebergs", "Kraken", "Weed sea", "Drowned spires", "Ghost ship", "Storm", "Lonely rock", "Pirate ship", "Sea-beast bones", "Sea battle"},
	"ice":      {"Ice sheet", "Pack ice", "Ice ridges", "Blue ice", "Ice spires", "Crevasses", "Meltwater lakes", "Ice cliffs", "Frozen ship", "Ice tower", "Hunters’ camp", "Giant’s bones", "Ice-fishing camp", "Mammoth herd", "Ice palace"},
	"cavern":   {"Cave floor", "Stalagmites", "Mushroom grove", "Underground lake", "Crystal cave", "Chasm", "Lava vein", "Glowworm cave", "Dwarven hall", "Underground river", "Bone pit", "Dark city", "Mine tracks", "Spider lair", "Fungus village", "Treasure hoard", "Crystal heart"},
}
