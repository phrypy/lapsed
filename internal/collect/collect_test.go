package collect

import "testing"

func TestParseCrontab(t *testing.T) {
	const crontab = `# m h dom mon dow command
PATH=/usr/local/bin:/usr/bin

0 3 * * * /usr/local/bin/backup.sh --full
@daily /usr/bin/clean-tmp
*/5 * * * * curl https://example.com/ping
not a job line
`
	jobs := parseCrontab([]byte(crontab), "crontab")
	if len(jobs) != 3 {
		t.Fatalf("got %d jobs, want 3", len(jobs))
	}
	if jobs[0].CronExpr != "0 3 * * *" || jobs[0].Command != "/usr/local/bin/backup.sh --full" {
		t.Errorf("job0 = %+v", jobs[0])
	}
	if jobs[1].CronExpr != "@daily" || jobs[1].Command != "/usr/bin/clean-tmp" {
		t.Errorf("job1 = %+v", jobs[1])
	}
	if jobs[1].ID != "clean-tmp" {
		t.Errorf("job1 ID = %q, want clean-tmp", jobs[1].ID)
	}
}

func TestDecodeExit(t *testing.T) {
	cases := map[int]int{0: 0, 256: 1, 512: 2, 15: 15}
	for in, want := range cases {
		if got := decodeExit(in); got != want {
			t.Errorf("decodeExit(%d) = %d, want %d", in, got, want)
		}
	}
}
