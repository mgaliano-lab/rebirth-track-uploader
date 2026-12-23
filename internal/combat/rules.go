package combat

// Daño evitable por jefe (id del encuentro del juego) y hechizo. Los ids salen de registros reales;
// un jefe que no está acá se puntúa sin esta parte.
type rule int

const (
	everyone rule = iota + 1 // nadie debería comérselo
	notTanks                 // al tanque le toca; a los demás, no
)

var avoidable = map[int]map[int64]rule{
	1084: { // Onyxia
		1297431: everyone,                  // Erupción de lava (grietas)
		1297588: everyone, 21138: everyone, // Aliento (fase 2)
		17086: everyone, 18351: everyone, 18564: everyone, 18576: everyone, 18584: everyone, 18596: everyone, 18609: everyone, 18617: everyone,
		15847: notTanks,                  // Barrido de cola
		18435: notTanks,                  // Aliento de llamas (de frente)
		19983: notTanks, 68868: notTanks, // Rajar
	},
}
