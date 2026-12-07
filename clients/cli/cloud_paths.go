package cli

import (
	"github.com/anytty/anytty/access/account"
	accessruntime "github.com/anytty/anytty/access/runtime"
)

// v3CloudEnrollmentRecordPath 返回 Cloud enrollment record 路径。
func v3CloudEnrollmentRecordPath() string {
	return accessruntime.EnrollmentRecordPath()
}

// v3CloudDisabledPath 返回 Cloud runtime disabled marker 路径。
func v3CloudDisabledPath() string {
	return accessruntime.DisabledPath()
}

// v3CloudAccountSessionPath 返回可选 Cloud 控制端登录的 owner-only session 路径。
func v3CloudAccountSessionPath() string {
	return account.DefaultSessionPath()
}
