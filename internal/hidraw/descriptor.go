package hidraw

// Usage identifies a top-level HID collection.
type Usage struct {
	Page uint16
	ID   uint16
}

// TopLevelUsages parses enough of a HID report descriptor to return the
// application collections' usages. It is intentionally small: only global
// Usage Page and local Usage items are needed to distinguish the vendor
// configuration interface (Usage Page 0xffff, Usage 2).
func TopLevelUsages(desc []byte) []Usage {
	var (
		usagePage uint16
		usages    []Usage
		depth     int
		out       []Usage
	)
	for i := 0; i < len(desc); {
		prefix := desc[i]
		i++
		size := int(prefix & 0x03)
		if size == 3 {
			size = 4
		}
		if i+size > len(desc) {
			break
		}
		var data uint32
		for j := 0; j < size; j++ {
			data |= uint32(desc[i+j]) << (8 * j)
		}
		i += size
		typ := (prefix >> 2) & 0x03
		tag := prefix >> 4
		switch typ {
		case 1: // Global
			if tag == 0 { // Usage Page
				usagePage = uint16(data)
			}
		case 2: // Local
			if tag == 0 { // Usage
				u := Usage{Page: usagePage, ID: uint16(data)}
				if size == 4 {
					u.Page = uint16(data >> 16)
					u.ID = uint16(data)
				}
				usages = append(usages, u)
			}
		case 0: // Main
			switch tag {
			case 0x0a: // Collection
				if depth == 0 {
					out = append(out, usages...)
				}
				depth++
			case 0x0c: // End Collection
				if depth > 0 {
					depth--
				}
			}
			usages = usages[:0]
		}
	}
	return out
}

func IsVendorConfig(usages []Usage) bool {
	for _, u := range usages {
		if u.Page == 0xffff && u.ID == 2 {
			return true
		}
	}
	return false
}
