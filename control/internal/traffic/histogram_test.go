package traffic

import "testing"

func TestBucketAdd(t *testing.T) {
	tests := []struct {
		name    string
		record  Record
		blocked bool
		want    bucket
	}{
		{
			name:   "2xx_status_and_bytes",
			record: Record{S: 204, B: 10, RT: 0.001},
			want:   bucket{count: 1, s2: 1, bytes: 10, hist: [nLat]uint32{0: 1}},
		},
		{
			name:   "3xx_status_and_bytes",
			record: Record{S: 301, B: 20, RT: 0.020},
			want:   bucket{count: 1, s3: 1, bytes: 20, hist: [nLat]uint32{7: 1}},
		},
		{
			name:   "4xx_status_and_bytes",
			record: Record{S: 404, B: 30, RT: 0.2},
			want:   bucket{count: 1, s4: 1, bytes: 30, hist: [nLat]uint32{12: 1}},
		},
		{
			name:   "5xx_status_and_bytes",
			record: Record{S: 503, B: 40, RT: 0.25},
			want:   bucket{count: 1, s5: 1, bytes: 40, hist: [nLat]uint32{13: 1}},
		},
		{
			name:   "latency_overflow",
			record: Record{S: 200, RT: 61},
			want:   bucket{count: 1, s2: 1, hist: [nLat]uint32{27: 1}},
		},
		{
			name:    "blocked_request",
			record:  Record{S: 429, B: 50, RT: 0.001},
			blocked: true,
			want:    bucket{count: 1, s4: 1, blocked: 1, bytes: 50, hist: [nLat]uint32{0: 1}},
		},
		{
			name:   "banned_request",
			record: Record{S: 403, B: 60, RT: 0.001, BN: "banned"},
			want:   bucket{count: 1, s4: 1, banned: 1, bytes: 60, hist: [nLat]uint32{0: 1}},
		},
		{
			name:   "queued_request",
			record: Record{S: 429, B: 70, RT: 0.001, WR: "queue"},
			want:   bucket{count: 1, s4: 1, queued: 1, bytes: 70, hist: [nLat]uint32{0: 1}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got bucket
			got.add(&tt.record, tt.blocked)
			if got != tt.want {
				t.Errorf("bucket after add = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestBucketMerge(t *testing.T) {
	t.Run("matches adding all records to one bucket", func(t *testing.T) {
		records := []struct {
			record  Record
			blocked bool
		}{
			{record: Record{S: 204, B: 10, RT: 0.001}},
			{record: Record{S: 301, B: 20, RT: 0.020}},
			{record: Record{S: 404, B: 30, RT: 0.2, BN: "banned"}, blocked: true},
			{record: Record{S: 503, B: 40, RT: 0.25, WR: "queue"}},
		}

		var left, right, all bucket
		for i, tt := range records {
			all.add(&tt.record, tt.blocked)
			if i < 2 {
				left.add(&tt.record, tt.blocked)
			} else {
				right.add(&tt.record, tt.blocked)
			}
		}

		left.merge(&right)
		if left != all {
			t.Fatalf("merged bucket = %+v, want all records = %+v", left, all)
		}

		for _, tt := range []struct {
			name string
			q    float64
		}{
			{name: "p50", q: 0.5},
			{name: "p95", q: 0.95},
			{name: "p99", q: 0.99},
		} {
			t.Run(tt.name, func(t *testing.T) {
				if got, want := left.quantile(tt.q), all.quantile(tt.q); got != want {
					t.Errorf("merged quantile(%g) = %g, want %g", tt.q, got, want)
				}
			})
		}
	})
}

func TestBucketQuantile(t *testing.T) {
	var distribution bucket
	for i := 0; i < 90; i++ {
		distribution.add(&Record{S: 200, RT: 0.002}, false)
	}
	for i := 0; i < 10; i++ {
		distribution.add(&Record{S: 200, RT: 0.25}, false)
	}
	tests := []struct {
		name   string
		bucket bucket
		q      float64
		want   float64
	}{
		{name: "empty", q: 0.5, want: 0},
		{name: "p50", bucket: distribution, q: 0.5, want: 2},
		{name: "p95", bucket: distribution, q: 0.95, want: 300},
		{name: "p99", bucket: distribution, q: 0.99, want: 300},
		{name: "one_millisecond_bound", bucket: bucket{hist: [nLat]uint32{0: 1}}, q: 0.5, want: 1},
		{name: "two_hundred_millisecond_bound", bucket: bucket{hist: [nLat]uint32{12: 1}}, q: 0.5, want: 200},
		{name: "overflow", bucket: bucket{hist: [nLat]uint32{27: 1}}, q: 0.99, want: 60000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.bucket.quantile(tt.q); got != tt.want {
				t.Errorf("quantile(%g) = %g, want %g", tt.q, got, tt.want)
			}
		})
	}
}
