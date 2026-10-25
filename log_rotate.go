package main

import (
	"errors"
	"io/fs"
	"os"
)

// logRotateLimit é o tamanho a partir do qual um log gira na abertura. O
// tray.log levou ~50 dias para chegar a 7 MB, então girar só ao abrir basta.
const logRotateLimit int64 = 5 << 20

// rotateIfLarge renomeia path para path+".1" quando passa do limite. Só
// os.Rename, sem apagar o .1 antes: no Windows o rename já sobrescreve o
// destino, e um rename que falha (outro processo com o arquivo aberto) não
// pode custar o .1 anterior.
func rotateIfLarge(path string, limit int64) (bool, error) {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if st.Size() <= limit {
		return false, nil
	}
	if err := os.Rename(path, path+".1"); err != nil {
		return false, err
	}
	return true, nil
}
