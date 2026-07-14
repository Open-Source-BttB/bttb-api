package jobs

// Advisory-lock IDs for scheduled jobs.
//
// These numbers are arbitrary but must be:
// - stable across deployments (all instances use the same IDs)
// - unique per job (different jobs should not share an ID)
//
// Keeping them as constants avoids accidental collisions.
const (
	LockDailyUserEmail   int64 = 10001
	LockAdminDigestEmail int64 = 10002
	LockAdminDigestCSV   int64 = 10003
	LockDailyUserReport  int64 = 10004
	LockSurveyMonkeySync int64 = 10005
	LockEmailDispatcher  int64 = 10006
	LockEmailOutbox      int64 = 10007
	LockWytPlaylistRefresh int64 = 10008
)
