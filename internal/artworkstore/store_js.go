//go:build js

package artworkstore

import (
	"fmt"
	"io/fs"
	"slices"
	"syscall/js"
)

const cacheName = "s30-card-art-v1"

type browserStore struct{}

// Open defers browser storage access until a background worker needs it.
func Open(_ string) (Store, error) {
	return browserStore{}, nil
}

func (browserStore) Get(url string) (data []byte, err error) {
	defer recoverJSError(&err)
	cache, err := openCache()
	if err != nil {
		return nil, err
	}
	response, err := await(cache.Call("match", url))
	if err != nil {
		return nil, err
	}
	if response.IsUndefined() || response.IsNull() {
		return nil, fs.ErrNotExist
	}
	reader := response.Get("body").Call("getReader")
	defer reader.Call("releaseLock")
	for {
		result, err := await(reader.Call("read"))
		if err != nil {
			return nil, err
		}
		if result.Get("done").Bool() {
			return data, nil
		}
		chunk := result.Get("value")
		if chunk.Get("byteLength").Float() > float64(MaxImageBytes-len(data)) {
			_, _ = await(reader.Call("cancel"))
			return nil, ErrTooLarge
		}
		n := chunk.Length()
		data = slices.Grow(data, n)
		js.CopyBytesToGo(data[len(data):len(data)+n], chunk)
		data = data[:len(data)+n]
	}
}

func (browserStore) Put(url string, data []byte) (err error) {
	if len(data) > MaxImageBytes {
		return ErrTooLarge
	}
	defer recoverJSError(&err)
	cache, err := openCache()
	if err != nil {
		return err
	}
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	response := js.Global().Get("Response").New(bytes)
	_, err = await(cache.Call("put", url, response))
	return err
}

func openCache() (js.Value, error) {
	storage := js.Global().Get("Reflect").Call("get", js.Global(), "caches")
	if storage.IsUndefined() || storage.IsNull() {
		return js.Undefined(), fmt.Errorf("browser Cache API unavailable")
	}
	return await(storage.Call("open", cacheName))
}

type promiseResult struct {
	value js.Value
	err   error
}

// await must run outside a JavaScript callback so the browser can settle the promise.
func await(promise js.Value) (js.Value, error) {
	done := make(chan promiseResult, 1)
	resolve := js.FuncOf(func(_ js.Value, args []js.Value) any {
		value := js.Undefined()
		if len(args) > 0 {
			value = args[0]
		}
		done <- promiseResult{value: value}
		return nil
	})
	reject := js.FuncOf(func(_ js.Value, args []js.Value) any {
		reason := js.Undefined()
		if len(args) > 0 {
			reason = args[0]
		}
		msg := js.Global().Get("String").Invoke(reason).String()
		done <- promiseResult{err: fmt.Errorf("browser cache: %s", msg)}
		return nil
	})
	defer resolve.Release()
	defer reject.Release()
	promise.Call("then", resolve, reject)
	result := <-done
	return result.value, result.err
}

func recoverJSError(err *error) {
	if recovered := recover(); recovered != nil {
		*err = fmt.Errorf("browser cache: %v", recovered)
	}
}
