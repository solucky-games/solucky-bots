package brain

import "math/rand/v2"

var (
	titles = []string{
		"Sir", "Baron", "Captain", "Chairman", "Professor", "Doctor", "Lady", "Madame", "Uncle", "Auntie", "Count", "Duchess", "Don",
		"Saint", "Agent", "Admiral", "Little", "Big", "Lucky", "Old", "Sergeant", "Judge", "Grandma", "Chef", "Inspector", "Mister",
		"Fat", "Slick", "Honest", "Reckless",
	}
	surnames = []string{
		"Purrcival", "Meowser", "Whiskerton", "Clawdia", "Noodle", "Biscuit", "Fluffington", "Tuna", "Mittens", "Pawsworth", "Pickles",
		"Scratchy", "Sardine", "Hairball", "Dumpling", "Purrnelope", "Meowgan", "Clawson", "Catsby", "Furball", "Nibbles", "Sashimi",
		"Waffles", "Pancake", "Moustache", "Anchovy", "Marmalade", "Pudding", "Zoomies", "Socks", "Kibble", "Gizmo", "Pounce", "Velcro",
		"Loaf", "Paws", "Jackpot", "Snickers", "Croissant", "Tofu", "Meatball", "Burrito", "Mochi", "Bagel", "Peanut", "Ziggy",
	}
)

// Name makes up a cat's name. The same seed always gives the same one, so an
// owner picks a name by its seed and never types one.
func Name(seed uint32) string {
	rng := rand.New(rand.NewPCG(uint64(seed), 0xca7))
	return titles[rng.IntN(len(titles))] + " " + surnames[rng.IntN(len(surnames))]
}
