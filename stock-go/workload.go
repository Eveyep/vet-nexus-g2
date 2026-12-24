package main

import (
	"fmt"
	"math/rand"
)

const (
	RequestsPerRun  = 500
	LoadRPS         = 1.0
	WindowS         = 600
	OutageStartS    = 60
	RetryDelayS     = 5
	MaxAttempts     = 3
	MaxQty          = 3
	LossWithLink    = 0.02
	LossDuringCut   = 0.20
	InitialPerSite  = 1500
	SKU             = "VAC-RAB-01"
	LossNone        = "none"
	LossRequest     = "request"
	LossResponse    = "response"
	ProtocolVersion = "1.0"
)

var Sites = []string{"SEDE-A", "SEDE-B"}

type Request struct {
	Seq         int    `json:"request_seq"`
	SentAtS     int    `json:"sent_at_s"`
	SiteID      string `json:"site_id"`
	OperationID string `json:"operation_id"`
	Attempt     int    `json:"attempt"`
	Qty         int    `json:"qty"`
	Loss        string `json:"loss_type"`
}

type pendingRetry struct {
	dueS int
	req  Request
}

func BuildWorkload(seed, outageS int) []Request {
	rng := rand.New(rand.NewSource(int64(seed)))
	requests := make([]Request, 0, RequestsPerRun)
	var pending []pendingRetry
	operations := 0

	for t := 0; t < RequestsPerRun; t++ {
		lossDraw, directionDraw, qtyDraw := rng.Float64(), rng.Float64(), 1+rng.Intn(MaxQty)

		var req Request
		if len(pending) > 0 && pending[0].dueS <= t {
			req = pending[0].req
			req.Attempt++
			pending = pending[1:]
		} else {
			req = Request{
				SiteID:      Sites[operations%len(Sites)],
				OperationID: fmt.Sprintf("OP-%02d-%03d", seed, operations+1),
				Attempt:     1,
				Qty:         qtyDraw,
			}
			operations++
		}
		req.Seq = t + 1
		req.SentAtS = t

		lossRate := LossWithLink
		if t >= OutageStartS && t < OutageStartS+outageS {
			lossRate = LossDuringCut
		}
		req.Loss = LossNone
		if lossDraw < lossRate {
			req.Loss = LossRequest
			if directionDraw >= 0.5 {
				req.Loss = LossResponse
			}
			if req.Attempt < MaxAttempts {
				pending = append(pending, pendingRetry{dueS: t + RetryDelayS, req: req})
			}
		}
		requests = append(requests, req)
	}
	return requests
}
