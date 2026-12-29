package framework

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	datadack "github.com/DataDack/datadack-go"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// AllowStopping is the switch for changes that DataDack makes only on a stopped
// VM.
func AllowStopping(changes string) schema.BoolAttribute {
	return schema.BoolAttribute{
		MarkdownDescription: "Lets Terraform stop the VM and start it again to change " + changes + ". " +
			"Without it such a change is an error, unless the VM is stopped already.",
		Optional: true,
	}
}

var vmLocks sync.Map // VM id to *sync.Mutex

// LockVM keeps other resources from changing the same VM until the returned
// function is called. Terraform works on many at once, and a VM that is
// stopping refuses everything else.
func LockVM(id string) (unlock func()) {
	m, _ := vmLocks.LoadOrStore(id, &sync.Mutex{})
	m.(*sync.Mutex).Lock()
	return m.(*sync.Mutex).Unlock
}

// WhileStopped does something that needs the VM stopped. A VM that ran is
// started again, also when it failed.
func WhileStopped(ctx context.Context, c *datadack.Client, id string, do func() error) error {
	defer LockVM(id)()
	v, err := c.VMs.Get(ctx, id)
	if err != nil {
		return err
	}
	if v.Status == datadack.StatusStopped {
		return do()
	}
	if _, err := c.VMs.Stop(ctx, id); err != nil {
		return fmt.Errorf("stop the VM: %w", err)
	}
	err = do()
	// Even when the time is up: a VM must not stay down because of us.
	up, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
	defer cancel()
	if _, startErr := c.VMs.Start(up, id); startErr != nil {
		err = errors.Join(err, fmt.Errorf("the VM was stopped for this change and could not be started again: %w", startErr))
	}
	return err
}

// CheckMayStop finds a running VM that would have to stop, while planning.
func CheckMayStop(ctx context.Context, c *datadack.Client, diags *diag.Diagnostics, allowed types.Bool, id, field, change string) {
	if c == nil || allowed.ValueBool() {
		return
	}
	v, err := c.VMs.Get(ctx, id)
	if err != nil {
		AddError(diags, "check whether the VM is running", err)
		return
	}
	if v.Status != datadack.StatusStopped {
		diags.AddAttributeError(path.Root(field), "The VM must stop for this change",
			fmt.Sprintf("DataDack can %s only while the VM %s is stopped. Set allow_stopping_vm = true to let Terraform stop it and start it again, or stop it yourself first.", change, v.Name))
	}
}

// MachineTypeNames turns ids into names. A type that is no longer offered keeps
// the name that the state had in its place, or shows its id.
func MachineTypeNames(ctx context.Context, c *datadack.Client, ids, had []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := c.Catalog.MachineTypes(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for i, id := range ids {
		name := id
		if i < len(had) && had[i] != "" {
			name = had[i]
		}
		for _, t := range rows {
			if t.Is(id) {
				name = t.Name
			}
		}
		out = append(out, name)
	}
	return out, nil
}

// MachineTypeIDs turns names into ids.
func MachineTypeIDs(ctx context.Context, c *datadack.Client, names []string) ([]string, error) {
	var out []string
	for _, name := range names {
		t, err := c.Catalog.MachineTypeByName(ctx, name)
		if err != nil {
			return nil, err
		}
		out = append(out, t.ID)
	}
	return out, nil
}
