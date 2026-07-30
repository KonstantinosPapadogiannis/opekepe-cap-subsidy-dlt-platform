import { describe, it, expect } from 'vitest'
import {
  integerToGreekWords,
  amountInGreekWords,
} from '../../../frontends/bank-portal/src/lib/amountInWords'

// Το ποσό γράφεται ολογράφως πάνω στην εντολή πληρωμής που εγκρίνει ο υπάλληλος
// της τράπεζας. Λάθος κλίση εκεί είναι ορατό λάθος σε επίσημο έγγραφο, γι' αυτό
// κλειδώνονται εδώ και τα δύο γένη: ουδέτερο για τα «ευρώ», θηλυκό για τις
// «χιλιάδες».

describe('integerToGreekWords — ουδέτερο (συμφωνεί με «ευρώ»)', () => {
  it('μηδέν και μονάδες', () => {
    expect(integerToGreekWords(0)).toBe('μηδέν')
    expect(integerToGreekWords(1)).toBe('ένα')
    expect(integerToGreekWords(3)).toBe('τρία')
    expect(integerToGreekWords(4)).toBe('τέσσερα')
    expect(integerToGreekWords(9)).toBe('εννέα')
  })

  it('δεκάδες και δεκαεξάρια', () => {
    expect(integerToGreekWords(10)).toBe('δέκα')
    expect(integerToGreekWords(13)).toBe('δεκατρία')
    expect(integerToGreekWords(14)).toBe('δεκατέσσερα')
    expect(integerToGreekWords(19)).toBe('δεκαεννέα')
    expect(integerToGreekWords(20)).toBe('είκοσι')
    expect(integerToGreekWords(45)).toBe('σαράντα πέντε')
    expect(integerToGreekWords(99)).toBe('ενενήντα εννέα')
  })

  it('«εκατό» σκέτο, «εκατόν» όταν ακολουθεί αριθμός', () => {
    expect(integerToGreekWords(100)).toBe('εκατό')
    expect(integerToGreekWords(101)).toBe('εκατόν ένα')
    expect(integerToGreekWords(150)).toBe('εκατόν πενήντα')
    expect(integerToGreekWords(780)).toBe('επτακόσια ογδόντα')
    expect(integerToGreekWords(900)).toBe('εννιακόσια')
  })

  it('χιλιάδες — ο πολλαπλασιαστής κλίνεται στο θηλυκό', () => {
    expect(integerToGreekWords(1000)).toBe('χίλια')
    expect(integerToGreekWords(2000)).toBe('δύο χιλιάδες')
    expect(integerToGreekWords(3000)).toBe('τρεις χιλιάδες')
    expect(integerToGreekWords(4000)).toBe('τέσσερις χιλιάδες')
    expect(integerToGreekWords(13000)).toBe('δεκατρείς χιλιάδες')
    expect(integerToGreekWords(14000)).toBe('δεκατέσσερις χιλιάδες')
    expect(integerToGreekWords(21000)).toBe('είκοσι μία χιλιάδες')
    expect(integerToGreekWords(100000)).toBe('εκατό χιλιάδες')
    expect(integerToGreekWords(200000)).toBe('διακόσιες χιλιάδες')
    expect(integerToGreekWords(101000)).toBe('εκατόν μία χιλιάδες')
  })

  it('εκατομμύρια', () => {
    expect(integerToGreekWords(1_000_000)).toBe('ένα εκατομμύριο')
    expect(integerToGreekWords(2_000_000)).toBe('δύο εκατομμύρια')
    expect(integerToGreekWords(3_400_000)).toBe('τρία εκατομμύρια τετρακόσιες χιλιάδες')
  })
})

describe('amountInGreekWords — όπως γράφεται στην εντολή πληρωμής', () => {
  it('τα ποσά των σεναρίων μας', () => {
    expect(amountInGreekWords(780)).toBe('Επτακόσια ογδόντα ευρώ και 00/100')
    expect(amountInGreekWords(3900)).toBe('Τρεις χιλιάδες εννιακόσια ευρώ και 00/100')
    expect(amountInGreekWords(4950)).toBe('Τέσσερις χιλιάδες εννιακόσια πενήντα ευρώ και 00/100')
    expect(amountInGreekWords(6150)).toBe('Έξι χιλιάδες εκατόν πενήντα ευρώ και 00/100')
    expect(amountInGreekWords(10600)).toBe('Δέκα χιλιάδες εξακόσια ευρώ και 00/100')
    expect(amountInGreekWords(14400)).toBe('Δεκατέσσερις χιλιάδες τετρακόσια ευρώ και 00/100')
    expect(amountInGreekWords(103825)).toBe('Εκατόν τρεις χιλιάδες οκτακόσια είκοσι πέντε ευρώ και 00/100')
    expect(amountInGreekWords(107500)).toBe('Εκατόν επτά χιλιάδες πεντακόσια ευρώ και 00/100')
  })

  it('τα λεπτά μένουν κλάσμα, όπως στην τραπεζική γραφή', () => {
    expect(amountInGreekWords(2100.5)).toBe('Δύο χιλιάδες εκατό ευρώ και 50/100')
    expect(amountInGreekWords(0.07)).toBe('Μηδέν ευρώ και 07/100')
    expect(amountInGreekWords(1.99)).toBe('Ένα ευρώ και 99/100')
  })

  it('μηδενικό ποσό', () => {
    expect(amountInGreekWords(0)).toBe('Μηδέν ευρώ και 00/100')
  })
})
