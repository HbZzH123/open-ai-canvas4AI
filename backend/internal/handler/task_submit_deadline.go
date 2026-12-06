package handler

import (
	"context"
	"errors"
	"net/http"
	"time"

	"yingce/backend/internal/service"
)

// taskSubmitDeadline 是 POST /api/tasks 的提交上限。
//
// 这个 ctx 不再是“装饰”：它经 CreateTaskRequest.Ctx 一路传到 CreateTask →
// persistAdmittedTask → createTaskWithinStorageQuota → repository.WithContext，
// gorm 的每次读写都带同样的 context。截止时间一到：
//   - 正在等待数据库写锁/长事务的查询立即返回 context.DeadlineExceeded；
//   - storageMu 临界区里的写失败并释放锁，不会把后续提交排在一起；
//   - handler 拿到错误后返回 503，浏览器侧进入“生成失败 + 重新生成”。
const taskSubmitDeadline = 120 * time.Second

// taskSubmitContext 为提交请求派生带截止时间的上下文。
func taskSubmitContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), taskSubmitDeadline)
}

// taskSubmitError 把截止/取消翻译成可重试的 503。
// 提交本身是幂等的（clientOperationId + 平台回执），超时后重试不会重复建任务。
func taskSubmitError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return &service.AppError{
			Status:    http.StatusServiceUnavailable,
			Code:      http.StatusServiceUnavailable,
			Message:   "任务提交超时，服务端未完成创建，请重试",
			Retryable: true,
		}
	}
	return err
}
