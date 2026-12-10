package consensus

import (
	"github.com/SolFreire/Coincoin/node/internal/chain"
)

// LabCommit assina precommits para o bloco com as chaves de laboratório dos
// ids dados e anexa o certificado. Serve aos testes de quem usa blocos
// decididos (réplica, API) sem rodar o consenso inteiro.
func LabCommit(block chain.Block, round int64, ids ...string) (chain.Block, error) {
	block.Commit = &chain.Commit{Round: round}
	for _, id := range ids {
		key, err := LabKey(id)
		if err != nil {
			return chain.Block{}, err
		}
		vote, err := NewVote(key, id, TypePrecommit, block.Height, round, block.Hash())
		if err != nil {
			return chain.Block{}, err
		}
		block.Commit.Signatures = append(block.Commit.Signatures, chain.CommitSig{Validator: id, Signature: vote.Signature})
	}
	return block, nil
}
