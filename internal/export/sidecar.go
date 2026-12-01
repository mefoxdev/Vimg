package export

import "encoding/json"

// MetaJSON is the sidecar written next to the image: the frame size, the
// cells of a sheet or the steps of an animated file (with the delays as
// written), and the animations of the document (name, frame order, ms).
// image is the name of the file the metadata belongs to.
func MetaJSON(m Meta, image string) ([]byte, error) {
	m.Image = image
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
