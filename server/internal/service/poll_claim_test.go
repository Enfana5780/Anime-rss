package service

import "testing"

func TestClaimPendingPreventsDuplicateDispatch(t *testing.T) {
	a := &App{pending: map[int64]bool{}, checking: map[int64]bool{}}
	if !a.claimPending(7) {
		t.Fatal("first claim should succeed")
	}
	if a.claimPending(7) {
		t.Fatal("second claim should be rejected")
	}
	a.releasePending(7)
	if !a.claimPending(7) {
		t.Fatal("claim after release should succeed")
	}
}

func TestClaimDailyFillOncePerDay(t *testing.T) {
	a := &App{dailyFill: map[int64]string{}}
	if !a.claimDailyFill(3) {
		t.Fatal("first daily fill should be claimed")
	}
	if a.claimDailyFill(3) {
		t.Fatal("second daily fill should be rejected")
	}
}
