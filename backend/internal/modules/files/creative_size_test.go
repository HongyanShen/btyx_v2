package files_test

import (
	"baituber.cn/yanxuan/v2/internal/domain/enum"
	"baituber.cn/yanxuan/v2/internal/modules/files"
	"baituber.cn/yanxuan/v2/internal/platform/config"
	"baituber.cn/yanxuan/v2/internal/testkit"
	"testing"
)

func TestCreativeMaterialMaximumAndUploadScope(t *testing.T) {
	services := testkit.Service(t, "../../../..")
	services.Config.Storage = config.ObjectStorage{
		Bucket: "fixture",
		Prefix: "test/",
	}
	store := validStore()
	store.metadata.Size = files.CreativeMaterialMaximumSize
	services.FilesService.Store = store
	input := uploadInput()
	input.CreativeMaterial = true
	input.Size = files.CreativeMaterialMaximumSize
	ctx := t.Context()
	ticket, err := services.InitiateUpload(ctx, "admin", enum.RoleAdmin, input, "creative-full")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = services.CompleteUpload(ctx, "admin", ticket.ID); err != nil {
		t.Fatal(err)
	}

	if _, err = services.InitiateUpload(ctx, "member", enum.RoleUser, input, "creative-user"); err == nil {
		t.Fatal("用户不能签发运营素材凭据")
	}

	input.Size++
	if _, err = services.InitiateUpload(ctx, "admin", enum.RoleAdmin, input, "creative-over"); err == nil {
		t.Fatal("超过500MiB仍可上传")
	}

	input.CreativeMaterial = false
	input.Size = files.MaximumSize + 1
	if _, err = services.InitiateUpload(ctx, "admin", enum.RoleAdmin, input, "normal-over"); err == nil {
		t.Fatal("普通上传上限被扩大")
	}
}
