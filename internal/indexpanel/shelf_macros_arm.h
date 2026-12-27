#define SHELFHALF \
    WORD $0xe68f6075; WORD $0xe68f7475; \
    WORD $0xe6865817; WORD $0xe6877856

// SXTAH fuses the sign extension into the four positive additions.
#define SHELFADD \
    MOVM.IA.W (R2),[R5,R7]; \
    WORD $0xe6b84075; WORD $0xe6bb6077; \
    WORD $0xe6b95875; WORD $0xe6bc7877; \
    MOVM.IA.W [R4-R7],(R0)

#define SHELFSTORE \
    WORD $0xe6bf4075; MOVW R5->16,R5; \
    WORD $0xe6bf6077; MOVW R7->16,R7; \
    MOVM.IA.W [R4-R7],(R0)

#define SHELFSUB \
    WORD $0xe6185f75; WORD $0xe6197f77; \
    SHELFSTORE
