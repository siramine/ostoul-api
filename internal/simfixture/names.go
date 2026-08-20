package simfixture

// Moroccan given+family names for demo roster (screenshots / product guide).
// Index 0 is unused; seed_drv_N uses index N.
var seedDriverNames = []string{
	"",
	"Youssef El Amrani",
	"Salma Bennani",
	"Karim Tazi",
	"Omar El Fassi",
	"Rachid Mansouri",
	"Fatima Zahra Benali",
	"Hassan Chraibi",
	"Imane Ouazzani",
	"Mehdi Squalli",
	"Nawal Kettani",
	"Adil Berrada",
	"Samira Lahlou",
	"Anas Filali",
	"Houda Amrani",
	"Reda Benjelloun",
	"Ghita Kadiri",
	"Yassine Rami",
	"Meryem Touzani",
	"Sofiane Belkadi",
	"Lina Cherkaoui",
	"Amine Bouzid",
	"Sara Naciri",
	"Hicham El Ouardi",
	"Zineb Habibi",
	"Tarik Senhaji",
	"Ibtissam Zouiten",
	"Bilal Ait Taleb",
	"Rim El Ghazouani",
	"Othmane Boukhari",
	"Khadija Sebti",
	"Walid El Malki",
	"Aya Bennani",
	"Ismail Chafik",
	"Nada El Idrissi",
	"Hamza Tazi",
	"Sanae Fassi",
	"Younes Kadmiri",
	"Asmae Bouanani",
	"Marouane El Amrani",
	"Salma Ouazzani",
	"Karim Berrada",
	"Leila Mansouri",
	"Rachid Alaoui",
	"Fatima Zahra Chraibi",
	"Youssef Benali",
	"Nadia Squalli",
	"Omar Kettani",
	"Imane Filali",
	"Hassan Lahlou",
	"Salma Amrani",
}

func seedDriverName(n int) string {
	if n > 0 && n < len(seedDriverNames) {
		return seedDriverNames[n]
	}
	extras := []string{
		"Amine", "Sara", "Youssef", "Salma", "Karim", "Nadia", "Hassan", "Imane",
		"Omar", "Fatima", "Mehdi", "Nawal", "Reda", "Ghita", "Adil", "Samira",
	}
	families := []string{
		"El Amrani", "Bennani", "Tazi", "Alaoui", "Benali", "Chraibi", "Ouazzani", "Filali",
		"Lahlou", "Amrani", "Berrada", "Mansouri", "Kettani", "Squalli", "Idrissi", "Fassi",
	}
	return extras[n%len(extras)] + " " + families[(n/len(extras))%len(families)]
}
