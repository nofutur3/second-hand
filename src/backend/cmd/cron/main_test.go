package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"secondHand/internal/config"
	database2 "secondHand/internal/database"
	domain2 "secondHand/internal/domain"
	output2 "secondHand/internal/output"
)

// fakeRepo implements database2.Repository. notifyGoodOffers only ever
// calls GetProductsBySearchIDWithStatus and SetGoodOffer; every other method
// is an unused stub.
type fakeRepo struct {
	mu               sync.Mutex
	productsBySearch map[int64][]database2.ProductWithStatus
	goodOfferCalls   []goodOfferCall
}

type goodOfferCall struct {
	searchID, productID int64
}

func (f *fakeRepo) GetProductsBySearchID(ctx context.Context, searchID int64) ([]domain2.Product, error) {
	return nil, nil
}

func (f *fakeRepo) CreateSearch(ctx context.Context, keyword string) (*domain2.Search, error) {
	return nil, nil
}
func (f *fakeRepo) GetSearchByID(ctx context.Context, id int64) (*domain2.Search, error) {
	return nil, nil
}
func (f *fakeRepo) GetSearchByKeyword(ctx context.Context, keyword string) (*domain2.Search, error) {
	return nil, nil
}
func (f *fakeRepo) GetAllSearches(ctx context.Context) ([]domain2.Search, error) { return nil, nil }
func (f *fakeRepo) GetAllSearchesWithCounts(ctx context.Context) ([]database2.SearchWithCount, error) {
	return nil, nil
}
func (f *fakeRepo) UpdateSearchLastChecked(ctx context.Context, searchID int64) error { return nil }
func (f *fakeRepo) SetGoodOfferConfig(ctx context.Context, searchID int64, maxPrice, avgDiscountPct *float64) error {
	return nil
}
func (f *fakeRepo) DeleteSearch(ctx context.Context, searchID int64) error { return nil }
func (f *fakeRepo) CreateProduct(ctx context.Context, product *domain2.Product) error {
	return nil
}
func (f *fakeRepo) UpdateProduct(ctx context.Context, product *domain2.Product) error {
	return nil
}
func (f *fakeRepo) GetProductByURL(ctx context.Context, url string) (*domain2.Product, error) {
	return nil, nil
}
func (f *fakeRepo) GetActiveProductsBySearchID(ctx context.Context, searchID int64) ([]domain2.Product, error) {
	return f.GetProductsBySearchID(ctx, searchID)
}
func (f *fakeRepo) GetProductsBySearchIDWithStatus(ctx context.Context, searchID int64) ([]database2.ProductWithStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.productsBySearch[searchID], nil
}
func (f *fakeRepo) LinkProductToSearch(ctx context.Context, searchID, productID int64) error {
	return nil
}
func (f *fakeRepo) MarkProductsInactive(ctx context.Context, searchID int64, productIDs []int64) error {
	return nil
}
func (f *fakeRepo) SetProductHidden(ctx context.Context, searchID, productID int64, hidden bool) error {
	return nil
}
func (f *fakeRepo) SetGoodOffer(ctx context.Context, searchID, productID int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.goodOfferCalls = append(f.goodOfferCalls, goodOfferCall{searchID: searchID, productID: productID})
	return nil
}
func (f *fakeRepo) Close() {}

// countingNtfyServer returns a *output2.NtfyNotifier wired to a
// test server, plus a function reporting how many requests it received.
func countingNtfyServer(t *testing.T) (*output2.NtfyNotifier, func() int) {
	t.Helper()

	var mu sync.Mutex
	count := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	notifier := output2.NewNtfyNotifier(&config.NtfyConfig{
		URL:   server.URL,
		Topic: "snoopy",
		Token: "tk_test",
	})

	return notifier, func() int {
		mu.Lock()
		defer mu.Unlock()
		return count
	}
}

func TestNotifyGoodOffers_SendsForMatchingNewEbayListing(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 100.0
	search := domain2.Search{ID: 1, Keyword: "joy-con", MaxPrice: &maxPrice}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ID: 42, ShopSource: "ebay.com", Price: 50, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypeNew},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 1 {
		t.Fatalf("ntfy requests = %d, want 1", got)
	}
	if want := []goodOfferCall{{searchID: 1, productID: 42}}; !reflect.DeepEqual(repo.goodOfferCalls, want) {
		t.Fatalf("SetGoodOffer calls = %v, want %v", repo.goodOfferCalls, want)
	}
}

func TestNotifyGoodOffers_SkipsSearchWithoutThresholds(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	search := domain2.Search{ID: 1, Keyword: "joy-con"}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ShopSource: "ebay.com", Price: 1, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypeNew},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 (no thresholds configured)", got)
	}
	if len(repo.goodOfferCalls) != 0 {
		t.Fatalf("SetGoodOffer calls = %v, want none", repo.goodOfferCalls)
	}
}

func TestNotifyGoodOffers_SkipsNonEbayShop(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 100.0
	search := domain2.Search{ID: 1, Keyword: "joy-con", MaxPrice: &maxPrice}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ShopSource: "bazos.cz", Price: 50, URL: "https://bazos.cz/1"}, DiffType: domain2.DiffTypeNew},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 (non-ebay shop)", got)
	}
	if len(repo.goodOfferCalls) != 0 {
		t.Fatalf("SetGoodOffer calls = %v, want none", repo.goodOfferCalls)
	}
}

func TestNotifyGoodOffers_SkipsUnqualifyingDiffTypes(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 100.0
	search := domain2.Search{ID: 1, Keyword: "joy-con", MaxPrice: &maxPrice}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ShopSource: "ebay.com", Price: 50, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypeRemoved},
			{Product: domain2.Product{ShopSource: "ebay.com", Price: 50, URL: "https://ebay.com/2"}, DiffType: domain2.DiffTypePriceUp},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 (neither Removed nor PriceUp qualify)", got)
	}
	if len(repo.goodOfferCalls) != 0 {
		t.Fatalf("SetGoodOffer calls = %v, want none", repo.goodOfferCalls)
	}
}

func TestNotifyGoodOffers_PriceDownQualifies(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 100.0
	search := domain2.Search{ID: 1, Keyword: "joy-con", MaxPrice: &maxPrice}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ID: 7, ShopSource: "ebay.com", Price: 50, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypePriceDown},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 1 {
		t.Fatalf("ntfy requests = %d, want 1", got)
	}
	if want := []goodOfferCall{{searchID: 1, productID: 7}}; !reflect.DeepEqual(repo.goodOfferCalls, want) {
		t.Fatalf("SetGoodOffer calls = %v, want %v", repo.goodOfferCalls, want)
	}
}

func TestNotifyGoodOffers_DoesNotMatchAboveCeiling(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 10.0
	search := domain2.Search{ID: 1, Keyword: "joy-con", MaxPrice: &maxPrice}

	diffs := map[string][]domain2.ProductDiff{
		"joy-con": {
			{Product: domain2.Product{ShopSource: "ebay.com", Price: 999, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypeNew},
		},
	}

	repo := &fakeRepo{}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 (price above ceiling)", got)
	}
	if len(repo.goodOfferCalls) != 0 {
		t.Fatalf("SetGoodOffer calls = %v, want none", repo.goodOfferCalls)
	}
}

func TestNotifyGoodOffers_UnknownKeywordIsSkipped(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)

	diffs := map[string][]domain2.ProductDiff{
		"no-such-search": {
			{Product: domain2.Product{ShopSource: "ebay.com", Price: 1, URL: "https://ebay.com/1"}, DiffType: domain2.DiffTypeNew},
		},
	}

	notifyGoodOffers(context.Background(), &fakeRepo{}, notifier, nil, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 (keyword not in searches)", got)
	}
}

func TestNotifyGoodOffers_SkipsAlreadyNotifiedListing(t *testing.T) {
	notifier, requestCount := countingNtfyServer(t)
	maxPrice := 500.0
	search := domain2.Search{ID: 5, Keyword: "nothing ear 2", MaxPrice: &maxPrice}

	// Same eBay listing, re-converted to CZK at a slightly better rate.
	listing := domain2.Product{ID: 191366, ShopSource: "ebay.com", Price: 325.69, URL: "https://ebay.com/battery"}
	diffs := map[string][]domain2.ProductDiff{
		"nothing ear 2": {{Product: listing, DiffType: domain2.DiffTypePriceDown}},
	}

	stored := listing
	stored.Price = 326.10
	repo := &fakeRepo{productsBySearch: map[int64][]database2.ProductWithStatus{
		5: {{Product: stored, IsActive: true, IsGoodOffer: true}},
	}}
	notifyGoodOffers(context.Background(), repo, notifier, []domain2.Search{search}, diffs)

	if got := requestCount(); got != 0 {
		t.Fatalf("ntfy requests = %d, want 0 for an already-notified listing", got)
	}
	if len(repo.goodOfferCalls) != 0 {
		t.Fatalf("SetGoodOffer calls = %v, want none", repo.goodOfferCalls)
	}
}
