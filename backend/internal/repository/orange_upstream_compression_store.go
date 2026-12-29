// Orange 特有：管理操作走数据库，实际转发只读取本机策略，Redis 仅传递失效通知。
package repository

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

const orangePolicyChannel = "orange:compression:invalidate"

type orangePolicyKey struct {
	id       int64
	endpoint string
}
type orangePolicyStore struct {
	db         *sql.DB
	redis      *redis.Client
	mu         sync.RWMutex
	policies   map[orangePolicyKey]service.OrangeCompressionPolicy
	pending    map[orangePolicyKey]int64
	refreshed  time.Time
	lastTry    time.Time
	generation uint64
	refreshing atomic.Bool
	subscribed atomic.Bool
}

func ProvideOrangeHTTPUpstream(cfg *config.Config, db *sql.DB, rdb *redis.Client) service.HTTPUpstream {
	up := NewHTTPUpstream(cfg).(*httpUpstreamService)
	st := &orangePolicyStore{db: db, redis: rdb, policies: make(map[orangePolicyKey]service.OrangeCompressionPolicy), pending: make(map[orangePolicyKey]int64)}
	up.orangePolicies = st
	st.refresh()
	return up
}

func (s *httpUpstreamService) OrangeCompressionStore() service.OrangeCompressionStore {
	if s.orangePolicies == nil {
		return nil
	}
	return s.orangePolicies
}

func scanOrangePolicy(row interface{ Scan(...any) error }) (service.OrangeCompressionPolicy, error) {
	var p service.OrangeCompressionPolicy
	var raw []byte
	if err := row.Scan(&p.AccountID, &p.Endpoint, &p.Target, &p.CredentialRevision, &p.Version, &p.Mode, &raw); err != nil {
		return p, err
	}
	return p, json.Unmarshal(raw, &p.Results)
}

const orangePolicySelect = `SELECT p.account_id,p.endpoint,p.target,p.credential_revision,p.version,p.mode,p.results
 FROM orange_upstream_compression p`

func (s *orangePolicyStore) LoadPolicy(ctx context.Context, id int64, endpoint string) (service.OrangeCompressionPolicy, error) {
	p, err := scanOrangePolicy(s.db.QueryRowContext(ctx, orangePolicySelect+" WHERE p.account_id=$1 AND p.endpoint=$2", id, endpoint))
	if errors.Is(err, sql.ErrNoRows) {
		return service.OrangeCompressionPolicy{}, nil
	}
	return p, err
}

func (s *orangePolicyStore) SavePolicy(ctx context.Context, p service.OrangeCompressionPolicy) error {
	raw, err := json.Marshal(p.Results)
	if err != nil {
		return err
	}
	args := []any{p.AccountID, p.Endpoint, p.Target, p.CredentialRevision, p.Mode, string(raw)}
	query := `INSERT INTO orange_upstream_compression(account_id,endpoint,target,credential_revision,mode,results,version)
 VALUES($1,$2,$3,$4,$5,$6::jsonb,1) ON CONFLICT DO NOTHING`
	if p.Version > 0 {
		query = `UPDATE orange_upstream_compression SET target=$3,credential_revision=$4,mode=$5,results=$6::jsonb,version=version+1
   WHERE account_id=$1 AND endpoint=$2 AND version=$7`
		args = append(args, p.Version)
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return service.ErrOrangeCompressionConflict
	}
	p.Version++
	k := orangePolicyKey{p.AccountID, p.Endpoint}
	s.mu.Lock()
	if p.Version >= s.policies[k].Version {
		s.policies[k] = p
		s.generation++
		delete(s.pending, k)
	}
	s.mu.Unlock()
	if s.redis != nil {
		notify, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if err = s.redis.Publish(notify, orangePolicyChannel, "refresh").Err(); err != nil {
			slog.Warn("orange.compression.notify_failed")
		}
	}
	return nil
}

// 有流量才续订，避免临时实例、测试或停机后长期持有连接。
func (s *orangePolicyStore) subscribe() {
	if s.redis == nil || !s.subscribed.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer s.subscribed.Store(false)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		sub := s.redis.Subscribe(ctx, orangePolicyChannel)
		defer sub.Close()
		messages := sub.Channel()
		tick := time.NewTicker(15 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				s.refresh()
			case _, ok := <-messages:
				if !ok {
					return
				}
				s.refresh()
			}
		}
	}()
}

func (s *orangePolicyStore) refresh() {
	if !s.refreshing.CompareAndSwap(false, true) {
		return
	}
	defer s.refreshing.Store(false)
	s.mu.Lock()
	s.lastTry = time.Now()
	generation := s.generation
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, orangePolicySelect+` JOIN accounts a ON a.id=p.account_id
 WHERE a.deleted_at IS NULL AND a.type='apikey' AND a.platform IN ('openai','anthropic')`)
	if err != nil {
		slog.Warn("orange.compression.refresh_failed")
		return
	}
	defer rows.Close()
	fresh := make(map[orangePolicyKey]service.OrangeCompressionPolicy)
	for rows.Next() {
		p, err := scanOrangePolicy(rows)
		if err != nil {
			slog.Warn("orange.compression.invalid_state")
			return
		}
		fresh[orangePolicyKey{p.AccountID, p.Endpoint}] = p
	}
	if rows.Err() != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return
	}
	// 并发保存、拒绝持久化失败时保留本机更新，旧查询不能重新启用被拒算法。
	for k, old := range s.policies {
		if next, ok := fresh[k]; ok && (old.Version > next.Version || s.pending[k] >= next.Version) {
			fresh[k] = old
		} else {
			delete(s.pending, k)
		}
	}
	s.policies = fresh
	s.refreshed = time.Now()
}

func (s *orangePolicyStore) policy(k orangePolicyKey) (service.OrangeCompressionPolicy, bool) {
	s.subscribe()
	s.mu.RLock()
	p := s.policies[k]
	age := time.Since(s.refreshed)
	retry := time.Since(s.lastTry) >= 15*time.Second
	s.mu.RUnlock()
	if age >= 15*time.Second && retry && !s.refreshing.Load() {
		go s.refresh()
	}
	return p, age > 30*time.Second
}

func (s *orangePolicyStore) reject(p service.OrangeCompressionPolicy, code string, explicit bool) {
	s.updateRejectedPolicy(p, code, false, explicit)
}

func (s *orangePolicyStore) disableStream(p service.OrangeCompressionPolicy, code string) {
	s.updateRejectedPolicy(p, code, true, false)
}

func (s *orangePolicyStore) updateRejectedPolicy(p service.OrangeCompressionPolicy, code string, streamOnly, explicit bool) {
	k := orangePolicyKey{p.AccountID, p.Endpoint}
	s.mu.Lock()
	current := s.policies[k]
	if current.Version != p.Version || current.Coding(time.Now()) != code || s.pending[k] != 0 {
		s.mu.Unlock()
		return
	}
	c := current.Results.Codec(code)
	// 不支持未知长度上传不等于拒绝压缩。保留定长，绝不补发本次请求。
	c.Stream = false
	if !streamOnly && explicit {
		c.Rejected = true
		c.Result = "rejected"
		c.Enabled = false
	} else if !streamOnly {
		c.PausedUntil = time.Now().Add(10 * time.Minute).Unix()
	}
	s.policies[k] = current
	s.generation++
	s.pending[k] = current.Version
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := s.SavePolicy(ctx, current); err != nil {
			slog.Warn("orange.compression.pause_save_failed", "account_id", p.AccountID, "endpoint", p.Endpoint)
			if errors.Is(err, service.ErrOrangeCompressionConflict) {
				s.refresh()
			}
		}
	}()
}

// 不在数据库事务中等待模型调用。令牌到期后，旧请求不得释放下次测试的锁。
func (s *orangePolicyStore) ClaimProbe(ctx context.Context, id int64) (func(), error) {
	key := fmt.Sprintf("orange:compression:probe:%d", id)
	// 跨进程和低精度时钟下也要区分前后两次测试，避免旧请求误删新锁。
	token := rand.Text()
	ok, err := s.redis.SetNX(ctx, key, token, 90*time.Second).Result()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, service.ErrOrangeCompressionBusy
	}
	return func() {
		unlock, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.redis.Eval(unlock, `if redis.call('get',KEYS[1])==ARGV[1] then return redis.call('del',KEYS[1]) end return 0`, []string{key}, token)
	}, nil
}

const orangeCompressionStatsSQL = `
 WITH samples AS (
 SELECT CASE WHEN d.compression_verified IS TRUE AND d.attempts=1 AND d.switches=0
   AND d.request_bytes>0 AND d.sent_bytes>0 AND d.sent_bytes<=d.request_bytes
   AND (d.request_encoding IN ('zstd','gzip') OR (d.request_encoding='identity' AND d.request_bytes=d.sent_bytes))
 THEN d.request_encoding ELSE 'excluded' END AS encoding,d.request_bytes,d.sent_bytes
 FROM usage_logs u INNER JOIN orange_first_token_detail d ON d.usage_log_id=u.id
 WHERE u.account_id=$1 AND u.created_at>=now()-($2::int * interval '1 hour') AND u.created_at<=now()
 )
 SELECT encoding,count(*),coalesce(sum(request_bytes) FILTER(WHERE encoding<>'excluded'),0),
 coalesce(sum(sent_bytes) FILTER(WHERE encoding<>'excluded'),0) FROM samples GROUP BY encoding ORDER BY encoding`

func (s *orangePolicyStore) CompressionStats(ctx context.Context, id int64, hours int) ([]service.OrangeTrafficRow, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, orangeCompressionStatsSQL, id, hours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []service.OrangeTrafficRow{}
	for rows.Next() {
		var row service.OrangeTrafficRow
		if err = rows.Scan(&row.Encoding, &row.Count, &row.Raw, &row.Sent); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
