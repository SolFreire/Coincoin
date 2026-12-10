package consensus

import (
	"errors"
	"fmt"
	"testing"

	"github.com/SolFreire/Coincoin/node/internal/chain"
)

func TestQuorumETolerancia(t *testing.T) {
	cases := []struct{ n, f, quorum int }{
		{1, 0, 1}, {3, 0, 3}, {4, 1, 3}, {6, 1, 5}, {7, 2, 5}, {10, 3, 7},
	}
	for _, c := range cases {
		ids := make([]string, c.n)
		for i := range ids {
			ids[i] = fmt.Sprintf("v%d", i)
		}
		vs, err := LabValidatorSet(ids)
		if err != nil {
			t.Fatal(err)
		}
		if vs.MaxFaulty() != c.f || vs.Quorum() != c.quorum {
			t.Errorf("n=%d: f=%d quórum=%d; esperado f=%d quórum=%d", c.n, vs.MaxFaulty(), vs.Quorum(), c.f, c.quorum)
		}
		// Dois quóruns quaisquer se cruzam em pelo menos f+1 validadores.
		if overlap := 2*vs.Quorum() - c.n; overlap < c.f+1 {
			t.Errorf("n=%d: quóruns se cruzam em só %d", c.n, overlap)
		}
	}
}

func TestProponenteRodaComAlturaERodada(t *testing.T) {
	vs, _ := LabValidatorSet([]string{"n3", "n1", "n4", "n2"})
	got := []string{vs.Proposer(1, 0), vs.Proposer(2, 0), vs.Proposer(1, 1), vs.Proposer(1, 4)}
	want := []string{"n2", "n3", "n3", "n2"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("proponentes = %v; esperado %v", got, want)
			break
		}
	}
}

func certified(t *testing.T, vs *ValidatorSet, signers []string, round int64) chain.Block {
	t.Helper()
	genesis := chain.GenesisBlock(fmt.Sprintf("%064x", 1))
	block := chain.NewBlock(genesis, "n1", 1, nil)
	commit := &chain.Commit{Round: round}
	for _, id := range signers {
		key, _ := LabKey(id)
		vote, err := NewVote(key, id, TypePrecommit, block.Height, round, block.Hash())
		if err != nil {
			t.Fatal(err)
		}
		commit.Signatures = append(commit.Signatures, chain.CommitSig{Validator: id, Signature: vote.Signature})
	}
	block.Commit = commit
	return block
}

func TestCertificadoPrecisaDeQuorumDeAssinaturasVerdadeiras(t *testing.T) {
	vs, _ := LabValidatorSet([]string{"n1", "n2", "n3", "n4"})

	if err := vs.VerifyCommit(certified(t, vs, []string{"n1", "n2", "n4"}, 0)); err != nil {
		t.Errorf("certificado com 3 de 4: %v", err)
	}
	if err := vs.VerifyCommit(certified(t, vs, []string{"n1", "n2"}, 0)); !errors.Is(err, ErrNoQuorum) {
		t.Errorf("certificado com 2 de 4 = %v; esperado ErrNoQuorum", err)
	}

	repeated := certified(t, vs, []string{"n1", "n2", "n3"}, 0)
	repeated.Commit.Signatures[2] = repeated.Commit.Signatures[0]
	if err := vs.VerifyCommit(repeated); err == nil {
		t.Error("a mesma assinatura contada duas vezes passou")
	}

	otherRound := certified(t, vs, []string{"n1", "n2", "n3"}, 0)
	otherRound.Commit.Round = 1
	if err := vs.VerifyCommit(otherRound); !errors.Is(err, ErrBadSignature) {
		t.Errorf("precommits da rodada 0 apresentados como rodada 1 = %v", err)
	}

	tampered := certified(t, vs, []string{"n1", "n2", "n3"}, 0)
	tampered.Timestamp++
	if err := vs.VerifyCommit(tampered); !errors.Is(err, ErrBadSignature) {
		t.Errorf("bloco alterado depois de decidido = %v", err)
	}

	if err := vs.VerifyCommit(chain.NewBlock(chain.GenesisBlock(fmt.Sprintf("%064x", 1)), "n1", 1, nil)); !errors.Is(err, ErrNoQuorum) {
		t.Errorf("bloco sem certificado = %v", err)
	}
}

func TestVotoSoValeComAChaveDoValidador(t *testing.T) {
	vs, _ := LabValidatorSet([]string{"n1", "n2", "n3", "n4"})
	mallory, _ := LabKey("n4")
	forged, _ := NewVote(mallory, "n1", TypePrevote, 1, 0, "")
	if err := vs.VerifyVote(forged); !errors.Is(err, ErrBadSignature) {
		t.Errorf("voto de n1 assinado por n4 = %v", err)
	}

	key, _ := LabKey("n2")
	prevote, _ := NewVote(key, "n2", TypePrevote, 1, 0, "")
	prevote.Type = TypePrecommit
	if err := vs.VerifyVote(prevote); !errors.Is(err, ErrBadSignature) {
		t.Errorf("prevote apresentado como precommit = %v", err)
	}

	outsider, _ := LabKey("n9")
	stranger, _ := NewVote(outsider, "n9", TypePrevote, 1, 0, "")
	if err := vs.VerifyVote(stranger); !errors.Is(err, ErrNotValidator) {
		t.Errorf("voto de quem não é validador = %v", err)
	}
}

func TestPropostaSoDoProponenteDaRodada(t *testing.T) {
	vs, _ := LabValidatorSet([]string{"n1", "n2", "n3", "n4"})
	block := chain.NewBlock(chain.GenesisBlock(fmt.Sprintf("%064x", 1)), "n3", 1, nil)

	key, _ := LabKey("n2") // altura 1, rodada 0: proponente é n2
	right, _ := NewProposal(key, "n2", 0, -1, block)
	if err := vs.VerifyProposal(right); err != nil {
		t.Errorf("proposta do proponente certo: %v", err)
	}

	other, _ := LabKey("n3")
	wrong, _ := NewProposal(other, "n3", 0, -1, block)
	if err := vs.VerifyProposal(wrong); !errors.Is(err, ErrNotValidator) {
		t.Errorf("proposta de quem não é a vez = %v", err)
	}

	swapped := right
	swapped.Block.Timestamp++
	if err := vs.VerifyProposal(swapped); !errors.Is(err, ErrBadSignature) {
		t.Errorf("bloco trocado depois da assinatura = %v", err)
	}
}

func TestVotoRepetidoEConflitante(t *testing.T) {
	set := newVoteSet()
	a := Vote{Validator: "n1", BlockHash: "aa"}
	if added, conflict := set.add(a); !added || conflict != nil {
		t.Fatal("primeiro voto recusado")
	}
	if added, conflict := set.add(a); added || conflict != nil {
		t.Error("voto repetido contou de novo ou virou conflito")
	}
	if added, conflict := set.add(Vote{Validator: "n1", BlockHash: ""}); !added || conflict == nil {
		t.Error("voto diferente do mesmo validador não foi apontado como equivocação")
	}
	if set.count("aa") != 1 || set.count("") != 1 || set.total() != 1 {
		t.Errorf("contagem = %d em aa, %d em nil, %d validadores; o equivocador conta em cada voto que assinou, mas é um só",
			set.count("aa"), set.count(""), set.total())
	}
}
