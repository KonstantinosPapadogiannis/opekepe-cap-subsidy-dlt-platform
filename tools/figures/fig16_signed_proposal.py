#!/usr/bin/env python3
"""Σχήμα 16 — τι διαβάζει το protobuf.js σε ένα υπογεγραμμένο proposal.

Καμία «Part A» / «Μέρος Α». Η υποβολή στον peer είναι execute–order–validate.
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import matplotlib.pyplot as plt
from matplotlib.patches import FancyBboxPatch

import thesis_fig_style as S


def box(ax, y0, h, title, lines, face="#eef3f8", edge=S.BLUE):
    ax.add_patch(
        FancyBboxPatch(
            (0.02, y0), 0.96, h,
            boxstyle="round,pad=0.008,rounding_size=0.012",
            facecolor=face, edgecolor=edge, lw=1.4,
        )
    )
    ax.text(0.04, y0 + h - 0.028, title, fontsize=S.fs(12), fontweight="bold",
            color=S.BLUE, va="top", ha="left")
    y = y0 + h - 0.055
    for line in lines:
        ax.text(0.05, y, line, fontsize=S.fs(10.2), color=S.INK, va="top",
                family="DejaVu Sans", linespacing=1.25)
        y -= 0.031


def main():
    S.apply_style()
    fig = plt.figure(figsize=(8.4, 10.4))
    ax = fig.add_axes([0.02, 0.02, 0.96, 0.916])
    ax.set_xlim(0, 1)
    ax.set_ylim(0, 1)
    ax.axis("off")

    fig.suptitle("Signed proposal / envelope — what protobuf.js walks",
                 x=0.04, y=0.990, ha="left", va="top",
                 fontsize=S.fs(13.6), fontweight="bold")
    fig.text(0.04, 0.948,
             "field numbers from fabric-protos · decode before SIGN_FABRIC · not a builder",
             fontsize=S.fs(10), color=S.MUTED, ha="left", style="italic")

    box(ax, 0.541, 0.443, "Round 1 — ProposedTransaction", [
        "peer.Proposal { header:1, payload:2 }",
        "common.Header",
        "channel_header:1  →  type, channel_id (4), tx_id (5)",
        "signature_header:2  →  creator = msp.SerializedIdentity",
        "mspid:1   id_bytes:2 (cert PEM, normalisePEM)",
        "ChaincodeProposalPayload.input → ChaincodeInvocationSpec",
        "ChaincodeSpec.chaincode_id.name",
        "ChaincodeInput.args (function + arguments)",
        "Wallet signs SHA-256(Proposal.ProposalBytes)",
        "Web Crypto hashes internally — server must not pre-hash",
        "Signature stored on SignedProposal.signature (DER low-S)",
    ])

    box(ax, 0.247, 0.272, "Round 2 — PreparedTransaction", [
        "common.Payload (already unwrapped, not the full Envelope)",
        "header:1 → common.Header, same shape as Round 1",
        "no signature field yet — Envelope.signature does not exist",
        "until this round's signing finishes",
        "Wallet signs SHA-256(Payload bytes)",
        "Then FarmerGateway submit → peer (execute–order–validate)",
    ])

    box(ax, 0.027, 0.198, "DER / low-S / singular()", [
        "DER: SEQUENCE { INTEGER r, INTEGER s }",
        "If s > n/2 then s := n − s (low-S). Fabric rejects high-S.",
        "singular(): if a protobuf field repeats, decode throws —",
        "parser differential (first vs last) is refused, not guessed.",
    ], face="#fff6e4", edge=S.AMBER)

    S.save(fig, "F16-signed-proposal")


if __name__ == "__main__":
    main()
