package api

// The frost: the December community event. At Starts the site ices over
// (the platform's FrostEvent.svelte) and its grants are sealed in ice. Every
// hour anyone ships from then until Ends earns them embers, which they lay
// on the grant they want; a grant thaws once enough embers are laid on it to
// melt all its ice. A ship earns as soon as it's submitted, without waiting
// for review; once it's reviewed it earns for the hours the reviewer passed,
// so a deflation takes some back and a rejection takes them all.
//
// Embers taken back that were already laid stop counting (each person's
// earliest handfuls count first, as far as what they've earned goes), and
// the ice they'd melted comes back. A grant that has thawed stays thawed,
// though: the ice that would come back on it goes on the frozen grants
// instead, the first of them first. And once the frost ends the ice stays
// as it was, so what the shop has unlocked stays unlocked.

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/scherepi/crossroads-backend/auth"
	"github.com/scherepi/crossroads-backend/db"
	"github.com/scherepi/crossroads-backend/respond"
)

// FrostGoal is when the frost comes, when counting stops, and how much ice
// each grant holds. A zero Starts turns the event off.
type FrostGoal struct {
	Starts      time.Time
	Ends        time.Time
	StepSeconds int64 // shipped time each grant's ice is worth
	Steps       int   // how many grants there are
}

// FrostGrants are the grants sealed in the frost, in the order Home shows
// them. The first Steps of them are in play.
var FrostGrants = []string{"mouse", "keyboard", "audio", "monitor"}

// FrostEmbersPerHour is what each hour shipped during the frost earns.
const FrostEmbersPerHour = 10

func (g FrostGoal) grants() []string {
	return FrostGrants[:min(g.Steps, len(FrostGrants))]
}

// ice is the embers it takes to thaw one grant: a step's worth of hours.
func (g FrostGoal) ice() int64 {
	return g.StepSeconds * FrostEmbersPerHour / 3600
}

type frostGrantJSON struct {
	ID          string  `json:"id"`
	Ice         int64   `json:"ice"`           // embers it takes to thaw
	Melted      int64   `json:"melted"`        // embers laid on it so far
	ThawedBy    *string `json:"thawed_by"`     // who laid the last of them, once it's thawed
	ThawedByYou bool    `json:"thawed_by_you"` // that was the viewer
}

// frostLeaderJSON is one place on the frost's leaderboard.
type frostLeaderJSON struct {
	Name string `json:"name"` // as their profile names them, or "Someone" if it isn't public
	Laid int64  `json:"laid"`
	You  bool   `json:"you"`
	// Favorite is the grant they've laid the most embers on.
	Favorite string `json:"favorite"`
}

// frostLeaders is how many places the leaderboard shows.
const frostLeaders = 10

type frostJSON struct {
	StartsAt      *time.Time        `json:"starts_at"` // null: no frost planned
	EndsAt        time.Time         `json:"ends_at"`
	Now           time.Time         `json:"now"`          // the server's clock, to time the frost's arrival by
	Seconds       int64             `json:"seconds"`      // shipped by everyone since it came
	StepSeconds   int64             `json:"step_seconds"` // what each grant's ice is worth
	Steps         int               `json:"steps"`
	EmbersPerHour int               `json:"embers_per_hour"`
	Grants        []frostGrantJSON  `json:"grants"`
	Leaders       []frostLeaderJSON `json:"leaders"` // who has laid the most embers
	Embers        struct {
		Earned int64 `json:"earned"` // from the viewer's hours shipped since it came
		Laid   int64 `json:"laid"`
	} `json:"embers"`
}

// frostGrant is one grant as the frost stands now.
type frostGrant struct {
	Melted   int64 // embers on it, up to its ice
	Thawed   bool
	ThawedBy db.FrostSettledRow
}

// frostBook is the frost's embers as they stand now: rejected and deflated
// ships taken back, and what the frost has settled kept (see the top of
// this file).
type frostBook struct {
	grants  map[string]frostGrant
	laid    map[int64]int64            // each person's laid embers that still count
	on      map[int64]map[string]int64 // and on which grants
	first   map[int64]int64            // each person's first handful, for ties
	firstOn map[int64]map[string]int64 // and their first on each grant
}

// frostBook works out the frost with q. Reading it can settle something
// for good: a grant whose embers have reached its ice thaws, and the first
// read after the frost ends keeps each grant's ice as it is.
func (a *API) frostBook(ctx context.Context, q *db.Queries) (frostBook, error) {
	g := a.Frost
	book := frostBook{laid: map[int64]int64{}, on: map[int64]map[string]int64{}, first: map[int64]int64{}, firstOn: map[int64]map[string]int64{}}
	lays, err := q.FrostLays(ctx, db.FrostLaysParams{EmbersPerHour: FrostEmbersPerHour, StartsAt: g.Starts, EndsAt: g.Ends})
	if err != nil {
		return book, err
	}
	live := map[string]int64{} // embers on each grant that still count
	last := map[string]int64{} // who laid the last handful on it
	for _, l := range lays {
		live[l.GrantID] += l.Counted
		last[l.GrantID] = l.UserID
		if _, ok := book.first[l.UserID]; !ok {
			book.first[l.UserID] = l.ID
			book.on[l.UserID] = map[string]int64{}
			book.firstOn[l.UserID] = map[string]int64{}
		}
		if _, ok := book.firstOn[l.UserID][l.GrantID]; !ok {
			book.firstOn[l.UserID][l.GrantID] = l.ID
		}
		book.laid[l.UserID] += l.Counted
		book.on[l.UserID][l.GrantID] += l.Counted
	}
	ice := g.ice()
	over := !g.Starts.IsZero() && !time.Now().Before(g.Ends)
	// Twice at most: once more, to read back what the first time settled.
	for range 2 {
		rows, err := q.FrostSettled(ctx)
		if err != nil {
			return book, err
		}
		settled := map[string]db.FrostSettledRow{}
		for _, row := range rows {
			settled[row.GrantID] = row
		}
		// Ice that would come back on a thawed grant goes on the frozen ones.
		var owed int64
		for _, id := range g.grants() {
			if settled[id].ThawedBy != nil {
				owed += max(0, ice-live[id])
			}
		}
		book.grants = map[string]frostGrant{}
		wrote := false
		for _, id := range g.grants() {
			s := settled[id]
			switch {
			case s.ThawedBy != nil:
				book.grants[id] = frostGrant{Melted: ice, Thawed: true, ThawedBy: s}
				continue
			case s.FinalMelted != nil:
				book.grants[id] = frostGrant{Melted: min(ice, *s.FinalMelted)}
				continue
			}
			take := min(owed, live[id])
			owed -= take
			melted := min(ice, live[id]-take)
			book.grants[id] = frostGrant{Melted: melted}
			if melted >= ice && ice > 0 {
				who := last[id]
				if err := q.SettleFrostThaw(ctx, db.SettleFrostThawParams{GrantID: id, ThawedBy: &who}); err != nil {
					return book, err
				}
				wrote = true
			}
			if over {
				if err := q.SettleFrostEnd(ctx, db.SettleFrostEndParams{GrantID: id, FinalMelted: &melted}); err != nil {
					return book, err
				}
				wrote = true
			}
		}
		if !wrote {
			break
		}
	}
	return book, nil
}

// leaders is who has laid the most embers that still count, most first, up
// to n of them; a tie goes to whoever started laying first.
func (b frostBook) leaders(n int) []int64 {
	var ids []int64
	for id, laid := range b.laid {
		if laid > 0 {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(x, y int64) int {
		if b.laid[x] != b.laid[y] {
			return cmp.Compare(b.laid[y], b.laid[x])
		}
		return cmp.Compare(b.first[x], b.first[y])
	})
	return ids[:min(n, len(ids))]
}

// favorite is the grant someone has laid the most embers on, or the first
// they laid on of those that tie.
func (b frostBook) favorite(user int64) string {
	best := ""
	for grant, n := range b.on[user] {
		if best == "" || n > b.on[user][best] || n == b.on[user][best] && b.firstOn[user][grant] < b.firstOn[user][best] {
			best = grant
		}
	}
	return best
}

// frostState is the frost as the viewer sees it, read with q.
func (a *API) frostState(r *http.Request, q *db.Queries) (frostJSON, error) {
	g := a.Frost
	ctx := r.Context()
	me := auth.User(ctx).ID
	now := time.Now()
	out := frostJSON{EndsAt: g.Ends, Now: now, StepSeconds: g.StepSeconds, Steps: g.Steps, EmbersPerHour: FrostEmbersPerHour}
	if !g.Starts.IsZero() {
		out.StartsAt = &g.Starts
	}
	out.Leaders = []frostLeaderJSON{}
	book, err := a.frostBook(ctx, q)
	if err != nil {
		return out, err
	}
	if !g.Starts.IsZero() && now.After(g.Starts) {
		if out.Seconds, err = q.CommunitySeconds(ctx, db.CommunitySecondsParams{StartsAt: g.Starts, EndsAt: g.Ends}); err != nil {
			return out, err
		}
		seconds, err := q.FrostUserSeconds(ctx, db.FrostUserSecondsParams{UserID: me, StartsAt: g.Starts, EndsAt: g.Ends})
		if err != nil {
			return out, err
		}
		out.Embers.Earned = seconds * FrostEmbersPerHour / 3600
		out.Embers.Laid = book.laid[me]
		ids := book.leaders(frostLeaders)
		people, err := q.FrostPeople(ctx, ids)
		if err != nil {
			return out, err
		}
		named := map[int64]db.FrostPeopleRow{}
		for _, p := range people {
			named[p.ID] = p
		}
		for _, id := range ids {
			p := named[id]
			out.Leaders = append(out.Leaders, frostLeaderJSON{Name: shownName(p.Name, p.NameCustomized, p.Public), Laid: book.laid[id], You: id == me, Favorite: book.favorite(id)})
		}
	}
	out.Grants = []frostGrantJSON{}
	for _, id := range g.grants() {
		gr := book.grants[id]
		gj := frostGrantJSON{ID: id, Ice: g.ice(), Melted: gr.Melted}
		if gr.Thawed {
			name := shownName(gr.ThawedBy.ThawedByName, gr.ThawedBy.ThawedByNameCustomized, gr.ThawedBy.ThawedByPublic)
			gj.ThawedBy = &name
			gj.ThawedByYou = *gr.ThawedBy.ThawedBy == me
		}
		out.Grants = append(out.Grants, gj)
	}
	return out, nil
}

// shownName is how the frost names someone to everyone: as their profile
// does, if it's public, and otherwise only as "Someone".
func shownName(name string, customized, public bool) string {
	if !public {
		return "Someone"
	}
	return publicName(name, customized)
}

// frostThawed is which of the frost's grants have thawed. Once a grant is
// in here it stays, whether or not the frost is still on.
func (a *API) frostThawed(ctx context.Context, q *db.Queries) (map[string]bool, error) {
	book, err := a.frostBook(ctx, q)
	if err != nil {
		return nil, err
	}
	thawed := map[string]bool{}
	for id, gr := range book.grants {
		thawed[id] = gr.Thawed
	}
	return thawed, nil
}

// withoutFrozen is items without those still locked behind a frost grant
// that hasn't thawed: the shop only has those once it has.
func (a *API) withoutFrozen(ctx context.Context, q *db.Queries, items []db.ShopItem) ([]db.ShopItem, error) {
	if !slices.ContainsFunc(items, func(i db.ShopItem) bool { return i.FrostGrant != nil }) {
		return items, nil
	}
	thawed, err := a.frostThawed(ctx, q)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(items, func(i db.ShopItem) bool { return i.FrostGrant != nil && !thawed[*i.FrostGrant] }), nil
}

// frost is GET /frost: whether the frost has come, how far each grant's ice
// has melted, and the viewer's embers.
func (a *API) frost(w http.ResponseWriter, r *http.Request) {
	out, err := a.frostState(r, a.Queries)
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	respond.JSON(w, http.StatusOK, out)
}

// layFrostEmbers is POST /frost/embers: lays up to `embers` of the viewer's
// embers on a grant, as many as they have and the grant's ice still needs,
// and answers as GET /frost does.
func (a *API) layFrostEmbers(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Grant  string `json:"grant"`
		Embers int64  `json:"embers"`
	}
	if !decode(w, r, &body) {
		return
	}
	g := a.Frost
	now := time.Now()
	switch {
	case g.Starts.IsZero() || now.Before(g.Starts):
		respond.Error(w, http.StatusConflict, "The frost hasn't come yet.")
		return
	case !now.Before(g.Ends):
		respond.Error(w, http.StatusConflict, "The frost is over: embers can't be laid any more.")
		return
	case body.Embers <= 0:
		respond.Error(w, http.StatusUnprocessableEntity, "Lay at least one ember.")
		return
	}
	known := false
	for _, id := range g.grants() {
		known = known || id == body.Grant
	}
	if !known {
		respond.Error(w, http.StatusUnprocessableEntity, "That isn't one of the frost's grants.")
		return
	}

	tx, err := a.Pool.Begin(r.Context())
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck // a no-op once committed
	err = func() error {
		q := a.Queries.WithTx(tx)
		if err := q.LockFrostEmbers(r.Context()); err != nil {
			return err
		}
		state, err := a.frostState(r, q)
		if err != nil {
			return err
		}
		var left int64
		for _, gj := range state.Grants {
			if gj.ID == body.Grant {
				left = gj.Ice - gj.Melted
			}
		}
		have := state.Embers.Earned - state.Embers.Laid
		switch {
		case left <= 0:
			return frostRefusal("That grant has already thawed.")
		case have <= 0:
			return frostRefusal("You have no embers to lay. Every hour you ship earns more.")
		}
		if err := q.LayFrostEmbers(r.Context(), db.LayFrostEmbersParams{
			UserID: auth.User(r.Context()).ID, GrantID: body.Grant, Embers: int32(min(body.Embers, left, have)),
		}); err != nil {
			return err
		}
		return tx.Commit(r.Context())
	}()
	var refused frostRefusal
	if errors.As(err, &refused) {
		respond.Error(w, http.StatusConflict, string(refused))
		return
	}
	if err != nil {
		respond.ServerError(w, r, err)
		return
	}
	a.frost(w, r)
}

// frostRefusal is a lay the frost turns down, with the reason to show.
type frostRefusal string

func (e frostRefusal) Error() string { return string(e) }
