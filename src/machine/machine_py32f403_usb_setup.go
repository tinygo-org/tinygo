//go:build py32f403xx && py32f403_usb

package machine

import (
	"machine/usb"
	"machine/usb/descriptor"
)

// PY32F403 RM section 23.3.2 shares one 64-byte FIFO per endpoint number.
// Reject bidirectional data endpoints and oversized descriptors.
func py32ValidateUSBDescriptor() {
	if usbVendorID() == 0 {
		panic("PY32F403 USB: set usb.VendorID before Configure")
	}
	if len(usbDescriptor.Device) != 18 || usbDescriptor.Device[0] != 18 ||
		usbDescriptor.Device[1] != descriptor.TypeDevice ||
		usbDescriptor.Device[7] != usb.EndpointPacketSize || usbDescriptor.Device[17] != 1 ||
		len(usbDescriptor.Configuration) < 9 || len(usbDescriptor.Configuration) > len(udd_ep_control_cache_buffer) {
		panic("PY32F403 USB: requires EP0=64 and one configuration <=256 bytes")
	}
	conf := usbDescriptor.Configuration
	if conf[0] != 9 || conf[1] != descriptor.TypeConfiguration ||
		conf[4] == 0 || conf[4] > usb.NumberOfInterfaces || conf[5] == 0 ||
		conf[7]&usb.CONFIG_REMOTE_WAKEUP != 0 {
		panic("PY32F403 USB: unsupported configuration")
	}
	var declared [NumberOfUSBEndpoints]uint32
	var declaredDirection [NumberOfUSBEndpoints]uint8
	for _, entry := range endPoints {
		ep := entry.Endpoint
		if ep == 0 {
			if entry.Config != usb.ENDPOINT_TYPE_CONTROL {
				panic("PY32F403 USB: EP0 must be control")
			}
			continue
		}
		if ep >= NumberOfUSBEndpoints ||
			(entry.Config&0x7f != usb.ENDPOINT_TYPE_BULK && entry.Config&0x7f != usb.ENDPOINT_TYPE_INTERRUPT) ||
			declaredDirection[ep] != 0 {
			panic("PY32F403 USB: each data endpoint needs its own FIFO number")
		}
		declared[ep] = entry.Config
		declaredDirection[ep] = py32EPOut
		if entry.Config&usb.EndpointIn != 0 {
			declaredDirection[ep] = py32EPIn
		}
	}

	var seenEndpoints [NumberOfUSBEndpoints]bool
	var interfaceEndpoints [usb.NumberOfInterfaces]uint8
	var expectedEndpoints [usb.NumberOfInterfaces]uint8
	var seenInterfaces uint8
	var currentInterface uint8
	haveInterface := false
	for offset := 9; offset < len(conf); {
		length := int(conf[offset])
		if length < 2 || length > len(conf)-offset {
			panic("PY32F403 USB: malformed configuration descriptor")
		}
		d := conf[offset : offset+length]
		switch d[1] {
		case descriptor.TypeInterface:
			if length < 9 || d[2] >= conf[4] || d[3] != 0 || seenInterfaces&(1<<d[2]) != 0 {
				panic("PY32F403 USB: only alternate setting zero is supported")
			}
			currentInterface = d[2]
			haveInterface = true
			seenInterfaces |= 1 << currentInterface
			expectedEndpoints[currentInterface] = d[4]
		case descriptor.TypeEndpoint:
			if length < 7 || !haveInterface {
				panic("PY32F403 USB: malformed endpoint descriptor")
			}
			address := d[2]
			ep := address & 0x7f
			if address&^uint8(0x87) != 0 || ep == 0 || ep >= NumberOfUSBEndpoints ||
				seenEndpoints[ep] || declaredDirection[ep] == 0 ||
				d[3] != uint8(declared[ep]&0x7f) ||
				address&usb.EndpointIn != uint8(declared[ep]&usb.EndpointIn) ||
				d[4] != usb.EndpointPacketSize || d[5] != 0 {
				panic("PY32F403 USB: descriptor/settings mismatch or shared FIFO")
			}
			seenEndpoints[ep] = true
			py32EndpointInterface[ep] = currentInterface
			interfaceEndpoints[currentInterface]++
		}
		offset += length
	}
	if seenInterfaces != uint8(1<<conf[4])-1 {
		panic("PY32F403 USB: missing interface descriptor")
	}
	for i := uint8(0); i < conf[4]; i++ {
		if expectedEndpoints[i] != interfaceEndpoints[i] {
			panic("PY32F403 USB: interface endpoint count mismatch")
		}
	}
	for ep := 1; ep < NumberOfUSBEndpoints; ep++ {
		if (declaredDirection[ep] != 0) != seenEndpoints[ep] {
			panic("PY32F403 USB: missing endpoint descriptor")
		}
	}
	for _, s := range [3]string{usbManufacturer(), usbProduct(), usbSerial()} {
		if len(s) > 126 {
			panic("PY32F403 USB: string descriptor too long")
		}
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				panic("PY32F403 USB: string descriptors must be ASCII")
			}
		}
	}
	usbDescriptor.Configure(usbVendorID(), usbProductID())
}

// Keep configuration and halt behavior local to F403.
// Other platforms retain the shared standard handler.
func py32HandleStandardSetup(setup usb.Setup) bool {
	value := uint16(setup.WValueL) | uint16(setup.WValueH)<<8
	switch setup.BRequest {
	case usb.GET_STATUS:
		if value != 0 || setup.WLength != 2 {
			return false
		}
		usb_trans_buffer[0], usb_trans_buffer[1] = 0, 0
		switch setup.BmRequestType {
		case usb.REQUEST_DEVICETOHOST | usb.REQUEST_DEVICE:
			if setup.WIndex != 0 {
				return false
			}
			if usbDescriptor.Configuration[7]&usb.CONFIG_POWERED_MASK != 0 {
				usb_trans_buffer[0] = 1 // self-powered; no remote wakeup support
			}
		case usb.REQUEST_DEVICETOHOST | usb.REQUEST_INTERFACE:
			if !py32ValidInterface(setup.WIndex) {
				return false
			}
		case usb.REQUEST_DEVICETOHOST | usb.REQUEST_ENDPOINT:
			ep, ok := py32SetupEndpoint(setup.WIndex, true)
			if !ok {
				return false
			}
			if ep != 0 && py32EndpointHalt[ep] {
				usb_trans_buffer[0] = 1
			}
		default:
			return false
		}
		sendDescriptorData(usb_trans_buffer[:2], setup.WLength)
		return true

	case usb.CLEAR_FEATURE, usb.SET_FEATURE:
		if setup.BmRequestType != usb.REQUEST_HOSTTODEVICE|usb.REQUEST_ENDPOINT ||
			value != 0 || setup.WLength != 0 {
			return false // endpoint halt only; remote wakeup is not advertised
		}
		ep, ok := py32SetupEndpoint(setup.WIndex, false)
		if !ok {
			return false
		}
		in := setup.WIndex&usb.EndpointIn != 0
		halt := setup.BRequest == usb.SET_FEATURE
		py32SetEndpointHalt(uint32(ep), in, halt)
		if usbStallHandler[ep] != nil && !usbStallHandler[ep](setup) {
			return false
		}
		if !py32Control.responded {
			SendZlp()
		}
		return true

	case usb.SET_ADDRESS:
		if setup.BmRequestType != usb.REQUEST_HOSTTODEVICE|usb.REQUEST_DEVICE ||
			value > 127 || setup.WIndex != 0 || setup.WLength != 0 || usbConfiguration != 0 {
			return false
		}
		return handleUSBSetAddress(setup)

	case usb.GET_DESCRIPTOR:
		return py32SendDescriptor(setup)

	case usb.GET_CONFIGURATION:
		if setup.BmRequestType != usb.REQUEST_DEVICETOHOST|usb.REQUEST_DEVICE ||
			value != 0 || setup.WIndex != 0 || setup.WLength != 1 {
			return false
		}
		return handleStandardSetup(setup)

	case usb.SET_CONFIGURATION:
		if setup.BmRequestType != usb.REQUEST_HOSTTODEVICE|usb.REQUEST_DEVICE ||
			setup.WIndex != 0 || setup.WLength != 0 ||
			(value != 0 && value != uint16(usbDescriptor.Configuration[5])) {
			return false
		}
		usbStopConfiguration()
		py32CloseEndpoints()
		if value != 0 {
			for _, entry := range endPoints {
				if entry.Endpoint != 0 {
					initEndpoint(entry.Endpoint, entry.Config)
				}
			}
			usbConfiguration = uint8(value)
			usbStartConfiguration()
		}
		SendZlp()
		return true

	case usb.GET_INTERFACE:
		if setup.BmRequestType != usb.REQUEST_DEVICETOHOST|usb.REQUEST_INTERFACE ||
			!py32ValidInterface(setup.WIndex) || value != 0 || setup.WLength != 1 {
			return false
		}
		usb_trans_buffer[0] = 0
		sendDescriptorData(usb_trans_buffer[:1], setup.WLength)
		return true

	case usb.SET_INTERFACE:
		if setup.BmRequestType != usb.REQUEST_HOSTTODEVICE|usb.REQUEST_INTERFACE ||
			!py32ValidInterface(setup.WIndex) || value != 0 || setup.WLength != 0 {
			return false
		}
		// Discard captured events and application jobs from the previous setting.
		py32USBGeneration.Set(py32USBGeneration.Get() + 1)
		for _, entry := range endPoints {
			if entry.Endpoint != 0 && uint16(py32EndpointInterface[entry.Endpoint]) == setup.WIndex {
				initEndpoint(entry.Endpoint, entry.Config)
			}
		}
		SendZlp()
		return true
	default:
		return false // unsupported/reserved standard requests must STALL
	}
}

func py32ValidInterface(index uint16) bool {
	return USBDev.InitEndpointComplete && index < uint16(usbDescriptor.Configuration[4])
}

func py32SetupEndpoint(address uint16, allowControl bool) (uint8, bool) {
	if address&^uint16(0x87) != 0 {
		return 0, false
	}
	ep := uint8(address & 0x7f)
	if ep == 0 {
		return 0, allowControl
	}
	if ep >= NumberOfUSBEndpoints || !USBDev.InitEndpointComplete {
		return 0, false
	}
	direction := uint8(py32EPOut)
	if address&usb.EndpointIn != 0 {
		direction = py32EPIn
	}
	return ep, py32EndpointDirection[ep] == direction
}

func py32SendDescriptor(setup usb.Setup) bool {
	if setup.BmRequestType != usb.REQUEST_DEVICETOHOST|usb.REQUEST_DEVICE {
		return false
	}
	switch setup.WValueH {
	case descriptor.TypeDevice, descriptor.TypeConfiguration, descriptor.TypeDeviceQualifier:
		if setup.WValueL != 0 || setup.WIndex != 0 {
			return false
		}
		sendDescriptor(setup)
		return true
	case descriptor.TypeString:
		if setup.WValueL == 0 {
			if setup.WIndex != 0 {
				return false
			}
			sendDescriptorData(usbLangInfo[:], setup.WLength)
			return true
		}
		if setup.WIndex != 0 && setup.WIndex != 0x0409 {
			return false
		}
		var s string
		switch setup.WValueL {
		case usb.IMANUFACTURER:
			s = usbManufacturer()
		case usb.IPRODUCT:
			s = usbProduct()
		case usb.ISERIAL:
			s = usbSerial()
		default:
			return false
		}
		// Encode the complete ASCII string before applying wLength, including
		// one-byte and odd-byte requests. Do not change other platforms' helper.
		length := 2*len(s) + 2
		usb_trans_buffer[0] = byte(length)
		usb_trans_buffer[1] = descriptor.TypeString
		for i := 0; i < len(s); i++ {
			usb_trans_buffer[2+2*i] = s[i]
			usb_trans_buffer[3+2*i] = 0
		}
		sendDescriptorData(usb_trans_buffer[:length], setup.WLength)
		return true
	default:
		return false
	}
}
