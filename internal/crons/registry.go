package crons

import "time"

type CronJob interface {
	Name() string
	Schedule() time.Duration
	Run()
}

var jobs []CronJob

func Register(job CronJob) {
	jobs = append(jobs, job)
}

func StartAll() {
	for _, job := range jobs {
		go func(j CronJob) {
			ticker := time.NewTicker(j.Schedule())
			defer ticker.Stop()

			for {
				<-ticker.C
				j.Run()
			}
		}(job)
	}
}
