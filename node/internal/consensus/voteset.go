package consensus

// voteSet guarda os votos de um tipo (prevote ou precommit) numa rodada.
//
// Um validador honesto vota uma vez por rodada. Se chegam dois votos
// diferentes assinados pelo mesmo validador, ele é bizantino (equivocação):
// o fato é apontado, e o voto conta para cada bloco em que ele assinou. Contar
// os dois é seguro, porque dois quóruns se cruzam em f+1 validadores e um
// deles é honesto, e é necessário para a vivacidade: se cada nó guardasse só
// o primeiro voto que viu, os honestos teriam visões diferentes da mesma
// rodada e poderiam nunca concordar.
type voteSet struct {
	votes map[string]map[string]Vote // validador → hash do bloco ("" é nil) → voto
	tally map[string]int             // hash → quantos validadores votaram nele
}

func newVoteSet() *voteSet {
	return &voteSet{votes: map[string]map[string]Vote{}, tally: map[string]int{}}
}

// add devolve added = true se o voto é novo. Se o validador já tinha votado
// em outra coisa nesta rodada, devolve esse voto anterior em conflict.
func (s *voteSet) add(vote Vote) (added bool, conflict *Vote) {
	mine := s.votes[vote.Validator]
	if _, seen := mine[vote.BlockHash]; seen {
		return false, nil
	}
	for _, previous := range mine {
		conflict = &previous
		break
	}
	if mine == nil {
		mine = map[string]Vote{}
		s.votes[vote.Validator] = mine
	}
	mine[vote.BlockHash] = vote
	s.tally[vote.BlockHash]++
	return true, conflict
}

func (s *voteSet) count(blockHash string) int { return s.tally[blockHash] }

// total conta validadores distintos, votem no que votarem.
func (s *voteSet) total() int { return len(s.votes) }

// quorumBlock devolve o bloco (não nil) que tem pelo menos quorum votos. Só
// um bloco pode chegar lá: dois quóruns teriam um honesto em comum, e um
// honesto não assina dois blocos na mesma rodada.
func (s *voteSet) quorumBlock(quorum int) (string, bool) {
	for hash, n := range s.tally {
		if hash != "" && n >= quorum {
			return hash, true
		}
	}
	return "", false
}

// signatures devolve as assinaturas dos votos no bloco dado, por validador.
func (s *voteSet) signatures(blockHash string) map[string][]byte {
	found := map[string][]byte{}
	for id, byHash := range s.votes {
		if vote, ok := byHash[blockHash]; ok {
			found[id] = vote.Signature
		}
	}
	return found
}
