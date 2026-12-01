package traffic

import (
	"testing"
	"time"
)

// A fixed time that is a multiple of both steps, so bucket starts are easy to read.
const bucketsNow = int64(1_800_000_000)

func seriesWith(ts ...int64) *series {
	var s series
	for _, t := range ts {
		s.add(t, &Record{S: 200, RT: 0.01}, false)
	}
	return &s
}

func starts(out []*bucket) []int64 {
	var got []int64
	for _, b := range out {
		got = append(got, b.start-bucketsNow)
	}
	return got
}

func sameStarts(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestBucketsFineWindowInTimeOrder(t *testing.T) {
	// Added newest first: the result is still sorted by start.
	s := seriesWith(bucketsNow-30, bucketsNow-600, bucketsNow-1200)
	step, out := s.buckets(bucketsNow, 15*time.Minute)
	if step != fineStep {
		t.Fatalf("step %d, want %d", step, fineStep)
	}
	if got := starts(out); !sameStarts(got, []int64{-600, -30}) {
		t.Fatalf("bucket starts relative to now: %v, want [-600 -30] (-1200 is outside)", got)
	}
}

func TestBucketsResolutionSwitchesAfterOneHour(t *testing.T) {
	s := seriesWith(bucketsNow - 120)
	for _, tc := range []struct {
		d    time.Duration
		step int64
	}{
		{5 * time.Minute, fineStep},
		{time.Hour, fineStep}, // exactly fineStep*fineSlots seconds: still fine
		{time.Hour + time.Second, coarseStep},
		{6 * time.Hour, coarseStep},
		{24 * time.Hour, coarseStep},
	} {
		step, out := s.buckets(bucketsNow, tc.d)
		if step != tc.step || len(out) != 1 {
			t.Fatalf("%v: step %d with %d buckets, want step %d with 1", tc.d, step, len(out), tc.step)
		}
	}
	// The coarse bucket holding now-120 starts at the 5-minute boundary before it.
	if _, out := s.buckets(bucketsNow, 6*time.Hour); out[0].start != bucketsNow-300 {
		t.Fatalf("coarse start %d, want now-300", out[0].start-bucketsNow)
	}
}

func TestBucketsWindowEdges(t *testing.T) {
	// 15 minutes: the window starts at now-900. A bucket starting there (requests at
	// now-900 .. now-891) is in; the one before it (now-910 .. now-901) is not.
	s := seriesWith(bucketsNow-895, bucketsNow-905)
	_, out := s.buckets(bucketsNow, 15*time.Minute)
	if got := starts(out); !sameStarts(got, []int64{-900}) {
		t.Fatalf("starts %v, want [-900]", got)
	}

	// Coarse, 6 hours: the window starts at now-21600. The 5-minute bucket starting
	// there is in; the one before it (now-21900 .. now-21601) is not.
	c := seriesWith(bucketsNow-21600+10, bucketsNow-21600-10)
	_, out = c.buckets(bucketsNow, 6*time.Hour)
	if got := starts(out); !sameStarts(got, []int64{-21600}) {
		t.Fatalf("coarse starts %v, want [-21600]", got)
	}
}

func TestBucketsCountOnlyTheLatestLapOfTheRing(t *testing.T) {
	// now-3630 and now-30 fall in the same fine slot, one lap (3600 s) apart.
	s := seriesWith(bucketsNow-3630, bucketsNow-30, bucketsNow-30)
	_, out := s.buckets(bucketsNow, 15*time.Minute)
	if len(out) != 1 || out[0].start != bucketsNow-30 || out[0].count != 2 {
		t.Fatalf("got %d buckets, first %+v; want one bucket at now-30 with 2 requests", len(out), out)
	}
}

func TestBucketsSkipEmptyAndFutureBuckets(t *testing.T) {
	var empty series
	if _, out := empty.buckets(bucketsNow, time.Hour); len(out) != 0 {
		t.Fatalf("an empty series gave %d buckets", len(out))
	}
	// A request stamped after now (clock skew) is not part of the window yet.
	s := seriesWith(bucketsNow+20, bucketsNow-20)
	_, out := s.buckets(bucketsNow, 15*time.Minute)
	if got := starts(out); !sameStarts(got, []int64{-20}) {
		t.Fatalf("starts %v, want [-20]", got)
	}
}
