package render

import (
	"encoding/json"
	"io"

	"github.com/phrypy/lapsed/internal/redact"
	"github.com/phrypy/lapsed/internal/scheduler"
)

// jsonSchemaVersion is bumped on any breaking change to the JSON shape, so CI
// consumers can pin it and detect drift.
const jsonSchemaVersion = 1

type jsonReport struct {
	SchemaVersion int         `json:"schemaVersion"`
	Summary       jsonSummary `json:"summary"`
	Jobs          []jsonJob   `json:"jobs"`
}

type jsonSummary struct {
	Total   int `json:"total"`
	Healthy int `json:"healthy"`
	Lapsed  int `json:"lapsed"`
}

type jsonJob struct {
	ID        string `json:"id"`
	Scheduler string `json:"scheduler"`
	Status    string `json:"status"`
	Schedule  string `json:"schedule"`
	Command   string `json:"command,omitempty"`
	Reason    string `json:"reason"`
	NextFire  string `json:"nextFire,omitempty"`
	LastExit  *int   `json:"lastExit,omitempty"`
}

// JSON writes the machine-readable report.
func JSON(w io.Writer, verdicts []scheduler.Verdict, redactOn bool) error {
	rep := jsonReport{SchemaVersion: jsonSchemaVersion}
	for _, v := range verdicts {
		switch {
		case v.Status.Lapsed():
			rep.Summary.Lapsed++
		case v.Status == scheduler.Healthy:
			rep.Summary.Healthy++
		}
		cmd := v.Job.Command
		if redactOn {
			cmd = redact.Command(cmd)
		}
		j := jsonJob{
			ID:        v.Job.ID,
			Scheduler: string(v.Job.Kind),
			Status:    string(v.Status),
			Schedule:  scheduleOf(v.Job),
			Command:   cmd,
			Reason:    v.Reason,
			LastExit:  v.LastExit,
		}
		if v.NextFire != nil {
			j.NextFire = v.NextFire.Format("2006-01-02T15:04:05Z07:00")
		}
		rep.Jobs = append(rep.Jobs, j)
	}
	rep.Summary.Total = len(verdicts)

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
