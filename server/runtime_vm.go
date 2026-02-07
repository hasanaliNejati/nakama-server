// Copyright 2018 The Nakama Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package server

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/dop251/goja"
	"go.uber.org/zap"
)

// JavaScriptVM represents a JavaScript virtual machine instance using goja
type JavaScriptVM struct {
	mu      sync.RWMutex
	runtime *goja.Runtime
	logger  *zap.Logger
	vmID    string
}

// NewJavaScriptVM creates a new JavaScript VM instance
func NewJavaScriptVM(vmID string, logger *zap.Logger) *JavaScriptVM {
	runtime := goja.New()

	console := runtime.NewObject()

	// helper برای تبدیل آرگومان‌ها
	exportArgs := func(call goja.FunctionCall) []interface{} {
		args := make([]interface{}, len(call.Arguments))
		for i, arg := range call.Arguments {
			args[i] = arg.Export()
		}
		return args
	}

	_ = console.Set("log", func(call goja.FunctionCall) goja.Value {
		logger.Info("[JS console.log]",
			zap.String("vmID", vmID),
			zap.Any("args", exportArgs(call)),
		)
		return goja.Undefined()
	})

	_ = console.Set("warn", func(call goja.FunctionCall) goja.Value {
		logger.Warn("[JS console.warn]",
			zap.String("vmID", vmID),
			zap.Any("args", exportArgs(call)),
		)
		return goja.Undefined()
	})

	_ = console.Set("error", func(call goja.FunctionCall) goja.Value {
		logger.Error("[JS console.error]",
			zap.String("vmID", vmID),
			zap.Any("args", exportArgs(call)),
		)
		return goja.Undefined()
	})

	runtime.Set("console", console)

	return &JavaScriptVM{
		runtime: runtime,
		logger:  logger,
		vmID:    vmID,
	}
}

// LoadScript loads and executes a JavaScript script in the VM
func (vm *JavaScriptVM) LoadScript(script string) error {
	vm.mu.Lock()
	defer vm.mu.Unlock()

	if script == "" {
		return errors.New("script cannot be empty")
	}

	_, err := vm.runtime.RunString(script)
	if err != nil {
		vm.logger.Error("Failed to load script in VM", zap.String("vmID", vm.vmID), zap.Error(err))
		return fmt.Errorf("failed to load script: %w", err)
	}

	vm.logger.Debug("Script loaded successfully", zap.String("vmID", vm.vmID))
	return nil
}

// CallFunction calls a JavaScript function in the VM
func (vm *JavaScriptVM) CallFunction(functionPath string, args ...interface{}) (interface{}, error) {
	vm.mu.RLock()
	defer vm.mu.RUnlock()

	parts := strings.Split(functionPath, ".")
	if len(parts) == 0 {
		return nil, errors.New("empty function path")
	}

	// Resolve path
	var (
		val    goja.Value = vm.runtime.Get(parts[0])
		parent *goja.Object
	)

	if goja.IsUndefined(val) {
		return nil, fmt.Errorf("'%s' is not defined", parts[0])
	}

	for i := 1; i < len(parts); i++ {
		obj := val.ToObject(vm.runtime)
		parent = obj
		val = obj.Get(parts[i])

		if goja.IsUndefined(val) {
			return nil, fmt.Errorf("'%s' is not defined", strings.Join(parts[:i+1], "."))
		}
	}

	// If it's a global function
	if parent == nil {
		parent = vm.runtime.GlobalObject()
	}

	fn, ok := goja.AssertFunction(val)
	if !ok {
		return nil, fmt.Errorf("'%s' is not a function", functionPath)
	}

	// Convert args
	gojaArgs := make([]goja.Value, len(args))
	for i, arg := range args {
		gojaArgs[i] = vm.runtime.ToValue(arg)
	}

	// Call with proper `this`
	result, err := fn(parent, gojaArgs...)
	if err != nil {
		vm.logger.Error("Failed to call function in VM",
			zap.String("vmID", vm.vmID),
			zap.String("function", functionPath),
			zap.Error(err))
		return nil, fmt.Errorf("failed to call '%s': %w", functionPath, err)
	}

	return result.Export(), nil
}

// GetVMID returns the VM identifier
func (vm *JavaScriptVM) GetVMID() string {
	return vm.vmID
}

// Destroy cleans up the VM resources
func (vm *JavaScriptVM) Destroy() {
	vm.mu.Lock()
	defer vm.mu.Unlock()
	vm.runtime = nil
}
