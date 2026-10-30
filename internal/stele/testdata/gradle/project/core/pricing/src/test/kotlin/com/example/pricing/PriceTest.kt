package com.example.pricing

import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Test

class PriceTest {
    // @verifies scn.pricing.222222222222
    @Test fun roundsCents() {
        assertEquals(1250, Math.round(12.495 * 100).toInt())
    }

    // @verifies scn.pricing.333333333333
    @Test fun failsOnPurpose() {
        assertEquals(3, 1 + 1)
    }

    // @verifies scn.pricing.444444444444
    @Test fun skipsWithoutCurrency() {
        assumeTrue(false)
    }

    @Test fun notAnchored() {}
}
