package payment

import "fmt"

type AdapterRegistry struct {
	adapters map[string]Adapter
}

func NewRegistry(ads ...Adapter) (*AdapterRegistry, error) {
	m := make(map[string]Adapter, len(ads))

	for _, ad := range ads {
		if _, dup := m[ad.Code()]; dup {
			return nil, fmt.Errorf("duplicate payment adapter: %s", ad.Code())
		}
		m[ad.Code()] = ad
	}
	return &AdapterRegistry{adapters: m}, nil
}

func (r *AdapterRegistry) get(code string) (Adapter, error) {
	ad, ok := r.adapters[code]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrAdapterNotFound, code)
	}
	return ad, nil
}

func (r *AdapterRegistry) depositAdapter(code string) (DepositAdapter, error) {
	ad, err := r.get(code)
	if err != nil {
		return nil, err
	}
	d, ok := ad.(DepositAdapter)
	if !ok {
		return nil, fmt.Errorf("%w: %s deposit", ErrNotSupported, code)
	}
	return d, nil
}

// func (r *Registry)payoutAdapter(code string)(PayoutAdapter,error){

// }
