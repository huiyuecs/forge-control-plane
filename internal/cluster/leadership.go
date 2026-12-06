package cluster

import (
	"context"
	"fmt"
	"os"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// Lead gates both the API writer and all tenant workers behind one lease.
// It is coordination, not storage-level fencing against arbitrary other writers.
func (r *Repository) Lead(ctx context.Context, namespace string, serve func(context.Context), lost func()) error {
	host, _ := os.Hostname()
	lock := &resourcelock.LeaseLock{LeaseMeta: metav1.ObjectMeta{Namespace: namespace, Name: "forge-control-plane-writer"}, Client: r.client.CoordinationV1(), LockConfig: resourcelock.ResourceLockConfig{Identity: fmt.Sprintf("%s-%d-%d", host, os.Getpid(), time.Now().UnixNano())}}
	elector, err := leaderelection.NewLeaderElector(leaderelection.LeaderElectionConfig{Lock: lock, LeaseDuration: 45 * time.Second, RenewDeadline: 15 * time.Second, RetryPeriod: 3 * time.Second, ReleaseOnCancel: false, Callbacks: leaderelection.LeaderCallbacks{OnStartedLeading: serve, OnStoppedLeading: lost}})
	if err != nil {
		return err
	}
	elector.Run(ctx)
	return nil
}
