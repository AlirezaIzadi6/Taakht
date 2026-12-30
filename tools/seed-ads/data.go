package main

import (
	"fmt"
	"math/rand/v2"
)

func int32Ptr(v int32) *int32 {
	return &v
}

var bulkDescriptions = []string{
	"تمیز و سالم، کم\u200cاستفاده، آماده معاوضه",
	"در حد نو، با جعبه و لوازم کامل",
	"استفاده\u200cشده ولی کاملاً سالم و قابل استفاده",
	"مدل استاندارد، معاوضه فقط حضوری در محدوده",
	"سالم و بدون خط و خش، معاوضه با کالای هم\u200cرده",
	"کم\u200cکارکرد و تمیز، فقط برای معاوضه",
	"کیفیت عالی، معاوضه در محله یا محدوده نزدیک",
	"کاملاً سالم و تست\u200cشده، آماده تحویل",
}

// buildBulkUserSlots returns a deterministic slice of usernames across u0001..u0500
// totaling 1000 slots (200x1, 175x2, 75x3, 25x4, 25x5 ads per user).
func buildBulkUserSlots() []string {
	slots := make([]string, 0, 1000)
	appendTier := func(start, end, adsPerUser int) {
		for u := start; u <= end; u++ {
			name := fmt.Sprintf("u%04d", u)
			for range adsPerUser {
				slots = append(slots, name)
			}
		}
	}
	appendTier(1, 200, 1)
	appendTier(201, 375, 2)
	appendTier(376, 450, 3)
	appendTier(451, 475, 4)
	appendTier(476, 500, 5)
	return slots
}

func pickWeightedLeaf(rng *rand.Rand, hotLeaves, otherLeaves []string) string {
	if len(otherLeaves) == 0 || (len(hotLeaves) > 0 && rng.IntN(2) == 0) {
		return hotLeaves[rng.IntN(len(hotLeaves))]
	}
	return otherLeaves[rng.IntN(len(otherLeaves))]
}

func pickDistinctWeightedLeaves(rng *rand.Rand, hotLeaves, otherLeaves []string, n int) []string {
	total := len(hotLeaves) + len(otherLeaves)
	if n > total {
		n = total
	}
	chosen := make([]string, 0, n)
	seen := make(map[string]bool, n)
	for len(chosen) < n {
		c := pickWeightedLeaf(rng, hotLeaves, otherLeaves)
		if !seen[c] {
			seen[c] = true
			chosen = append(chosen, c)
		}
	}
	return chosen
}

// GenerateBulkAds produces count deterministic demo Ads across u0001..u0500 (1..5 ads/user),
// using categories and active neighbourhoods from catalog (Tehran 65%, Shiraz 35%).
func GenerateBulkAds(count int, catalog TaxonomyCatalog) []DemoAd {
	if count <= 0 || len(catalog.LeafCategories) == 0 || len(catalog.TehranActive) == 0 || len(catalog.ShirazActive) == 0 {
		return nil
	}

	hotLimit := min(6, len(catalog.LeafCategories))
	hotLeaves := catalog.LeafCategories[:hotLimit]
	otherLeaves := catalog.LeafCategories[hotLimit:]

	rng := rand.New(rand.NewPCG(42, 100))
	userSlots := buildBulkUserSlots()
	ads := make([]DemoAd, 0, count)

	for i := 1; i <= count; i++ {
		username := userSlots[(i-1)%len(userSlots)]
		categoryID := pickWeightedLeaf(rng, hotLeaves, otherLeaves)
		nbPick := pickBulkNeighbourhood(i, rng, catalog)
		criteria := buildBulkCriteria(rng, catalog, hotLeaves, otherLeaves, nbPick)
		desc := fmt.Sprintf("%s (#%d)", bulkDescriptions[rng.IntN(len(bulkDescriptions))], i)
		ads = append(ads, DemoAd{
			Username:        username,
			CategoryID:      categoryID,
			NeighbourhoodID: nbPick.id,
			Description:     desc,
			Criteria:        criteria,
		})
	}

	return ads
}

type bulkNeighbourhoodPick struct {
	id      string
	allPool []string
	nbPool  []string
	hubPool []string
	inHub   bool
}

func pickBulkNeighbourhood(i int, rng *rand.Rand, catalog TaxonomyCatalog) bulkNeighbourhoodPick {
	// 65% Tehran, 35% Shiraz; 60% inside central hub, 40% across all active neighbourhoods.
	allPool := catalog.TehranActive
	hubPool := catalog.TehranHub
	if (i-1)%20 >= 13 {
		allPool = catalog.ShirazActive
		hubPool = catalog.ShirazHub
	}
	inHub := len(hubPool) > 0 && rng.IntN(10) < 6
	nbPool := allPool
	if inHub {
		nbPool = hubPool
	}
	return bulkNeighbourhoodPick{
		id:      nbPool[rng.IntN(len(nbPool))],
		allPool: allPool,
		nbPool:  nbPool,
		hubPool: hubPool,
		inHub:   inHub,
	}
}

func buildBulkCriteria(rng *rand.Rand, catalog TaxonomyCatalog, hotLeaves, otherLeaves []string, nb bulkNeighbourhoodPick) *Criteria {
	distances := []int32{2, 5, 10}
	roll := rng.IntN(20)
	switch {
	case roll < 12:
		// 60%: specific weighted categories (2..4) + same-city neighbourhoods (3..5) + distance.
		targetNbPool := nb.allPool
		if nb.inHub && rng.IntN(10) < 8 {
			targetNbPool = nb.hubPool
		}
		distIdx := 1 + rng.IntN(2) // mostly 5 or 10 km
		if rng.IntN(5) == 0 {
			distIdx = 0 // 20% strict 2 km
		}
		return &Criteria{
			TargetCategoryIDs:      pickDistinctWeightedLeaves(rng, hotLeaves, otherLeaves, 2+rng.IntN(3)),
			TargetNeighbourhoodIDs: pickDistinct(rng, targetNbPool, 3+rng.IntN(3)),
			MaxDistanceKm:          int32Ptr(distances[distIdx]),
		}
	case roll < 17:
		// 25%: specific weighted categories (2..3) + whole city + distance (5 or 10 km).
		return &Criteria{
			TargetCategoryIDs: pickDistinctWeightedLeaves(rng, hotLeaves, otherLeaves, 2+rng.IntN(2)),
			MaxDistanceKm:     int32Ptr(distances[1+rng.IntN(2)]),
		}
	case roll < 19 && len(catalog.ParentCategories) > 0:
		// 10%: parent category + whole city or hub + distance (5 or 10 km).
		var targetNbs []string
		if rng.IntN(2) == 0 {
			targetNbs = pickDistinct(rng, nb.nbPool, 3+rng.IntN(3))
		}
		return &Criteria{
			TargetCategoryIDs:      []string{catalog.ParentCategories[rng.IntN(len(catalog.ParentCategories))]},
			TargetNeighbourhoodIDs: targetNbs,
			MaxDistanceKm:          int32Ptr(distances[1+rng.IntN(2)]),
		}
	default:
		// 5%: any category in local neighbourhoods (creates realistic hot/high-match ads).
		return &Criteria{
			TargetNeighbourhoodIDs: pickDistinct(rng, nb.nbPool, 4+rng.IntN(3)),
			MaxDistanceKm:          int32Ptr(distances[1+rng.IntN(2)]),
		}
	}
}

func pickDistinct(rng *rand.Rand, pool []string, n int) []string {
	if n > len(pool) {
		n = len(pool)
	}
	chosen := make([]string, 0, n)
	seen := make(map[string]bool, n)
	for len(chosen) < n {
		item := pool[rng.IntN(len(pool))]
		if !seen[item] {
			seen[item] = true
			chosen = append(chosen, item)
		}
	}
	return chosen
}

// AllDemoAds returns the curated named-user Ads followed by bulkCount generated Ads.
func AllDemoAds(bulkCount int, catalog TaxonomyCatalog) []DemoAd {
	named := DefaultDemoAds()
	bulk := GenerateBulkAds(bulkCount, catalog)
	all := make([]DemoAd, 0, len(named)+len(bulk))
	all = append(all, named...)
	all = append(all, bulk...)
	return all
}

// DefaultDemoAds returns a curated set of demo Ads across the named users,
// covering active neighbourhoods in Tehran and Shiraz and diverse leaf categories.
func DefaultDemoAds() []DemoAd {
	return []DemoAd{
		{
			Username:        "ali",
			CategoryID:      "book-student-literature",
			NeighbourhoodID: "thr-amir-abad",
			Description:     "مجموعه ۵ جلد رمان کلاسیک فارسی و ترجمه، تمیز و بدون خط\u200cخوردگی",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"pot-kettle", "kitchen-utensils"},
				TargetNeighbourhoodIDs: []string{"thr-fatemi", "thr-behjat-abad"},
				MaxDistanceKm:          int32Ptr(5),
			},
		},
		{
			Username:        "ali",
			CategoryID:      "camping-outdoor",
			NeighbourhoodID: "thr-fatemi",
			Description:     "چادر کوهنوردی دو نفره ضدآب، فقط دو بار استفاده شده",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"toolbox", "book-student-literature"},
				MaxDistanceKm:     int32Ptr(10),
			},
		},
		{
			Username:        "sara",
			CategoryID:      "pot-kettle",
			NeighbourhoodID: "thr-behjat-abad",
			Description:     "قوری و کتری استیل دسته نسوز، نو و داخل جعبه",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"home-catering", "book-student-literature"},
				TargetNeighbourhoodIDs: []string{"thr-amir-abad", "thr-iranshahr"},
				MaxDistanceKm:          int32Ptr(5),
			},
		},
		{
			Username:        "sara",
			CategoryID:      "home-catering",
			NeighbourhoodID: "thr-iranshahr",
			Description:     "سرویس پذیرایی سرامیکی ۶ نفره سفید",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"cooking-utensils", "rugs-woolen-cloth"},
			},
		},
		{
			Username:        "reza",
			CategoryID:      "toolbox",
			NeighbourhoodID: "thr-abbas-abad-andisheh",
			Description:     "جعبه ابزار کامل خانگی ۴۰ تکه با آچار و پیچ\u200cگوشتی",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"dining-table", "furniture"},
				TargetNeighbourhoodIDs: []string{"thr-bahar"},
				MaxDistanceKm:          int32Ptr(2),
			},
		},
		{
			Username:        "mina",
			CategoryID:      "bookcase-shelf",
			NeighbourhoodID: "thr-jahad",
			Description:     "کتابخانه چوبی ۴ طبقه جمع\u200cوجور، مناسب اتاق کار",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"furniture", "carpet"},
				MaxDistanceKm:     int32Ptr(5),
			},
		},
		{
			Username:        "hossein",
			CategoryID:      "dining-table",
			NeighbourhoodID: "thr-bahar",
			Description:     "میز ناهارخوری ۴ نفره چوب راش با چهار صندلی",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"toolbox", "bookcase-shelf"},
				MaxDistanceKm:     int32Ptr(5),
			},
		},
		{
			Username:        "zahra",
			CategoryID:      "stationery",
			NeighbourhoodID: "shz-afif-abad",
			Description:     "ست لوازم طراحی و نقاشی با مدادرنگی حرفه\u200cای ۳۶ رنگ",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"leisure-hobbies-toys", "book-student-literature"},
				TargetNeighbourhoodIDs: []string{"shz-eram", "shz-ghasrodasht"},
				MaxDistanceKm:          int32Ptr(5),
			},
		},
		{
			Username:        "amir",
			CategoryID:      "leisure-hobbies-toys",
			NeighbourhoodID: "shz-eram",
			Description:     "بردگیم استراتژیک نسخه اصلی با تمام قطعات کامل",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"stationery", "camping-outdoor"},
				TargetNeighbourhoodIDs: []string{"shz-afif-abad", "shz-bagh-e-takht"},
				MaxDistanceKm:          int32Ptr(5),
			},
		},
		{
			Username:        "neda",
			CategoryID:      "clothing",
			NeighbourhoodID: "shz-ghasrodasht",
			Description:     "پالتو پشمی سایز مدیوم، رنگ شتری، بسیار تمیز",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"shoes-belt-bag", "bed-pillow-blanket"},
			},
		},
		{
			Username:        "kian",
			CategoryID:      "personal-toys",
			NeighbourhoodID: "shz-bagh-e-takht",
			Description:     "لگو کلکسیونی مدل سفینه فضایی، مونتاژ شده با دفترچه",
			Criteria: &Criteria{
				TargetCategoryIDs: []string{"leisure-hobbies-toys", "book-student-literature"},
				MaxDistanceKm:     int32Ptr(10),
			},
		},
		{
			Username:        "kian",
			CategoryID:      "cooking-utensils",
			NeighbourhoodID: "thr-amjadieh",
			Description:     "تابه چدنی دوطرفه مناسب گریل و پخت\u200cوپز",
		},
	}
}
